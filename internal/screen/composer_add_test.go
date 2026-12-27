package screen

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
)

// laravel is what the fake packagist.org answers about laravel.
const laravel = `{"results": [
	{"name": "laravel/pint", "description": "An opinionated code formatter for PHP.", "downloads": 98700000},
	{"name": "laravel/envoy", "description": "Elegant SSH tasks for PHP.", "downloads": 4200000},
	{"name": "laravel/installer", "description": "Laravel application installer.", "downloads": 41000000}
]}`

// atOnce is the pause of a test: it waits nothing.
func atOnce(_ time.Duration, msg tea.Msg) tea.Cmd {
	return func() tea.Msg { return msg }
}

// packagistSays makes the packagist.org of the screen of m answer what answer
// says of each text, and returns the texts that it was asked for.
func packagistSays(t *testing.T, m *machine, answer func(text string) (int, string)) <-chan string {
	t.Helper()

	asked := make(chan string, 100)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		text := r.URL.Query().Get("q")
		asked <- text

		status, body := answer(text)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)

	m.options.Composer = m.options.Composer.WithPackagist(server.URL)

	return asked
}

// boxMachine returns a machine with threeInstalled over a packagist.org that
// answers status and body, and what it is asked for.
func boxMachine(t *testing.T, status int, body string) (machine, <-chan string) {
	t.Helper()

	m := newMachine(t, spanish, approvedScene())
	writeGlobals(t, m, threeRequired, threeInstalled)
	answers(t, m, "stdout "+oneBehind)
	asked := packagistSays(t, &m, func(string) (int, string) { return status, body })

	return m, asked
}

// boxOpen returns the screen of boxMachine with the box of a new package open,
// in a terminal of 80 by height, and what packagist.org is asked for.
func boxOpen(t *testing.T, status int, body string, height int) (Model, <-chan string) {
	t.Helper()

	m, asked := boxMachine(t, status, body)

	return pressed(t, composerOpen(t, m, 80, height), "a"), asked
}

// typed returns the screen after each letter of text.
func typed(t *testing.T, m Model, text string) Model {
	t.Helper()

	for _, r := range text {
		m = pressed(t, m, string(r))
	}

	return m
}

func TestComposerAdd_ShowsTheScreenThatTheOwnerApproved(t *testing.T) {
	t.Parallel()

	m, _ := boxMachine(t, http.StatusOK, laravel)
	m.options.Color = true
	open := pressed(t, composerOpen(t, m, 80, 23), "a")

	consoletest.Screen(t, "screen-composer-add", typed(t, open, "laravel").View().Content)
}

// clock keeps the pauses that the screen asks for, which pass when the test
// says so.
type clock struct {
	lengths []time.Duration
	due     []tea.Msg
}

func (c *clock) pause(d time.Duration, msg tea.Msg) tea.Cmd {
	c.lengths = append(c.lengths, d)
	c.due = append(c.due, msg)

	return nil
}

// pass gives m every pause that waits, and returns it with the searches that
// they start, which have not run.
func (c *clock) pass(m Model) (Model, []tea.Cmd) {
	var searches []tea.Cmd

	for _, msg := range c.due {
		next, cmd := m.step(msg)
		m = next

		if cmd != nil {
			searches = append(searches, cmd)
		}
	}

	c.due = nil

	return m, searches
}

// boxOnClock returns the screen with the box open and a clock that the test
// moves, over a packagist.org that knows laravel.
func boxOnClock(t *testing.T) (Model, *clock, <-chan string) {
	t.Helper()

	open, asked := boxOpen(t, http.StatusOK, laravel, 23)
	ticks := &clock{}
	open.opts.Pause = ticks.pause

	return open, ticks, asked
}

// typedOnly returns the screen after each letter of text, without what the keys
// start.
func typedOnly(m Model, text string) Model {
	for _, r := range text {
		m, _ = m.step(press(string(r)))
	}

	return m
}

func TestComposerAdd_AsksOnceWhenTheUserStopsTyping(t *testing.T) {
	t.Parallel()

	open, ticks, asked := boxOnClock(t)
	open = typedOnly(open, "laravel q?")
	mustSay(t, open, "/ laravel q?", "Buscando en packagist.org")

	passed, searches := ticks.pass(open)
	if len(ticks.lengths) != 10 || ticks.lengths[9] != 300*time.Millisecond || len(searches) != 1 {
		t.Fatalf("pauses %v and %d searches, want ten pauses of 300ms and one search", ticks.lengths, len(searches))
	}

	mustSay(t, settled(t, passed, searches[0]), "laravel/pint", "98 M")

	if got := <-asked; got != "laravel q?" || len(asked) != 0 {
		t.Errorf("packagist.org was asked for %q and %d more, want once for %q", got, len(asked), "laravel q?")
	}
}

func TestComposerAdd_DropsAnAnswerThatComesLate(t *testing.T) {
	t.Parallel()

	for name, after := range map[string]string{"another_text": "x", "a_closed_box": "esc"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			open, ticks, _ := boxOnClock(t)
			passed, searches := ticks.pass(typedOnly(open, "l"))
			passed, _ = passed.step(press(after))
			late, _ := passed.step(foundMsg{seq: passed.composer.add.seq - 1})
			late = settled(t, late, searches[0])

			if len(late.composer.add.found) != 0 || strings.Contains(on(late), "laravel/pint") {
				t.Errorf("after %s the screen shows an old answer:\n%s", name, on(late))
			}
		})
	}
}

func TestComposerAdd_SaysThatNothingMatches(t *testing.T) {
	t.Parallel()

	open, _ := boxOpen(t, http.StatusOK, `{"results": []}`, 23)

	mustSay(t, typed(t, open, "zz"), "Ningún paquete de packagist.org coincide con \"zz\".", "3 paquetes globales")
}

func TestComposerAdd_SaysWhyASearchFailedAndEnterAsksAgain(t *testing.T) {
	t.Parallel()

	open, asked := boxOpen(t, http.StatusNotFound, "", 24)
	failed := typed(t, open, "a")
	mustSay(t, failed, "/ a", "ERROR", "404")
	<-asked

	mustSay(t, pressed(t, failed, "enter"), "ERROR")

	if got := len(asked); got != 1 {
		t.Errorf("enter after a failure asked %d times, want 1", got)
	}
}

func TestComposerAdd_TakesAPasteAsText(t *testing.T) {
	t.Parallel()

	open, asked := boxOpen(t, http.StatusOK, laravel, 23)
	next, cmd := open.step(tea.PasteMsg{Content: "laravel\r\npint\n"})
	mustSay(t, settled(t, next, cmd), "/ laravel pint", "laravel/envoy")

	if got := <-asked; got != "laravel pint" {
		t.Errorf("packagist.org was asked for %q, want %q", got, "laravel pint")
	}
}

func TestComposerAdd_TheWheelMovesAmongTheResults(t *testing.T) {
	t.Parallel()

	open, _ := boxOpen(t, http.StatusOK, laravel, 23)
	found := typed(t, open, "laravel")
	mustSay(t, found, "› laravel/pint")

	down := wheeled(t, found, tea.MouseWheelDown)
	mustSay(t, down, "› laravel/installer", "/ laravel")
	mustSay(t, wheeled(t, down, tea.MouseWheelUp), "› laravel/pint", "/ laravel")
}

func TestComposerAdd_CloseBringsTheListBack(t *testing.T) {
	t.Parallel()

	open, _ := boxOpen(t, http.StatusOK, laravel, 23)
	closed := pressed(t, typed(t, open, "la"), "esc")

	mustSay(t, closed, "› ● composer/composer")

	if strings.Contains(on(closed), "Agregar un paquete global") {
		t.Errorf("esc left the box open:\n%s", on(closed))
	}
}

func TestComposerAdd_NeedsAnActivePHP(t *testing.T) {
	t.Parallel()

	s := approvedScene()
	s.active = ""
	m := newMachine(t, spanish, s)
	writeGlobals(t, m, threeRequired, threeInstalled)

	after := pressed(t, composerOpen(t, m, 80, 24), "a")

	mustSay(t, after, "ERROR", "Ninguna versión de PHP está activa.")

	if after.adding() {
		t.Errorf("the box opened without an active PHP:\n%s", on(after))
	}
}

func TestComposerAdd_FitsEveryWindow(t *testing.T) {
	t.Parallel()

	open, _ := boxOpen(t, http.StatusOK, laravel, 23)
	found := typed(t, open, "l")

	for _, width := range []int{50, 80, 160} {
		for height := 12; height <= 40; height++ {
			sized, _ := found.step(tea.WindowSizeMsg{Width: width, Height: height})
			drawn := shown(sized)

			if len(drawn) != height || !strings.Contains(on(sized), "› laravel/pint") {
				t.Fatalf("%dx%d: %d lines, or no result:\n%s", width, height, len(drawn), on(sized))
			}

			for _, line := range drawn {
				if console.Width(ansi.Strip(line)) > width {
					t.Fatalf("%dx%d: a line is too wide: %q", width, height, line)
				}
			}
		}
	}
}
