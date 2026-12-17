package matrix

import (
	"bytes"
	"context"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
)

// testWait bounds every wait of a screen test. A wait runs out only when
// the screen never shows what the test expects, which fails the test.
const testWait = 10 * time.Second

// translator returns the translator of lang.
func translator(t *testing.T, lang i18n.Lang) *i18n.Translator {
	t.Helper()

	texts, err := i18n.New(lang)
	if err != nil {
		t.Fatalf("i18n.New(%q) error = %v", lang, err)
	}

	return texts
}

// options returns the options of a screen on service, in lang, with color
// off.
func options(t *testing.T, service *phpini.Service, lang i18n.Lang) Options {
	t.Helper()

	return Options{Service: service, Translator: translator(t, lang)}
}

// View draws the matrix alone, as the tests read it: its body, with no
// frame around it.
func (m Model) View() tea.View {
	return tea.NewView(strings.Join(m.Body(), "\n"))
}

// host stands in for the screen that the matrix is a child of: it gives the
// matrix its room, switches its tab on tab, quits on ctrl+c, and on q when
// the matrix takes no text, and keeps what the matrix tells it.
type host struct {
	matrix  Model
	notices []NoticeMsg
	failed  error
}

// Init starts the matrix.
func (h host) Init() tea.Cmd {
	return h.matrix.Init()
}

// Update gives msg to the matrix, after the keys that belong to the screen.
func (h host) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// The lines of the screen leave the last column of the terminal empty.
		h.matrix = h.matrix.Resize(msg.Width-1, msg.Height)

		return h, nil
	case tea.KeyPressMsg:
		if next, cmd, ok := h.press(msg); ok {
			return next, cmd
		}
	case NoticeMsg:
		h.notices = append(slices.Clone(h.notices), msg)

		return h, nil
	case FailedMsg:
		h.failed = msg.Err

		return h, tea.Quit
	case ApplyMsg:
		return h, func() tea.Msg { return msg.Run(context.Background()) }
	}

	var cmd tea.Cmd

	h.matrix, cmd = h.matrix.Update(msg)

	return h, cmd
}

// press applies a key that the screen takes for itself, ctrl+c, q and tab, and
// returns false for any other key.
func (h host) press(msg tea.KeyPressMsg) (host, tea.Cmd, bool) {
	free := !h.matrix.Typing() && !h.matrix.Busy()

	switch {
	case msg.String() == "ctrl+c", msg.String() == "q" && free:
		return h, tea.Quit, true
	case msg.String() == "tab" && free:
		h.matrix = h.matrix.Show(1 - h.matrix.face)

		return h, nil, true
	}

	return h, nil, false
}

// View draws the matrix.
func (h host) View() tea.View {
	return h.matrix.View()
}

// startScreen starts a screen over a fresh fixture in lang, in a terminal
// of width by height, and returns it once it shows the grid, which it does
// when the head of the first column is on its output.
func startScreen(t *testing.T, lang i18n.Lang, width, height int) *teatest.TestModel {
	t.Helper()

	_, service := phpinitest.NewService(t)

	return startProgram(t, options(t, service, lang), width, height)
}

// startProgram starts a screen with opts in a terminal of width by height,
// and returns it once it shows the grid.
func startProgram(t *testing.T, opts Options, width, height int) *teatest.TestModel {
	t.Helper()

	tm := teatest.NewTestModel(t, host{matrix: New(context.Background(), opts)}, teatest.WithInitialTermSize(width, height))
	waitFor(t, tm, opts.Translator.Text("screen.column_extension"))

	return tm
}

// waitFor waits until the output of the program holds text.
func waitFor(t *testing.T, tm *teatest.TestModel, text string) {
	t.Helper()

	teatest.WaitFor(t, tm.Output(), func(out []byte) bool { return bytes.Contains(out, []byte(text)) }, teatest.WithDuration(testWait))
}

// press returns the key press of name: a letter or a sign as itself, and
// a named key, like tab or ctrl+c, by its name.
func press(name string) tea.KeyPressMsg {
	named := map[string]tea.KeyPressMsg{
		"tab":       {Code: tea.KeyTab},
		"esc":       {Code: tea.KeyEscape},
		"enter":     {Code: tea.KeyEnter},
		"backspace": {Code: tea.KeyBackspace},
		"delete":    {Code: tea.KeyDelete},
		"space":     {Code: tea.KeySpace, Text: " "},
		"up":        {Code: tea.KeyUp},
		"down":      {Code: tea.KeyDown},
		"left":      {Code: tea.KeyLeft},
		"right":     {Code: tea.KeyRight},
		"pgup":      {Code: tea.KeyPgUp},
		"pgdown":    {Code: tea.KeyPgDown},
		"home":      {Code: tea.KeyHome},
		"end":       {Code: tea.KeyEnd},
		"ctrl+c":    {Code: 'c', Mod: tea.ModCtrl},
		"ctrl+s":    {Code: 's', Mod: tea.ModCtrl},
	}

	if msg, found := named[name]; found {
		return msg
	}

	return tea.KeyPressMsg{Code: []rune(name)[0], Text: name}
}

// quitWhenKeysReturn sends q to the program every few milliseconds until
// the function it returns runs. A screen that applies changes drops the keys
// it gets meanwhile, so the first q that it keeps is the first after its
// keys came back.
func quitWhenKeysReturn(tm *teatest.TestModel) (stop func()) {
	done := make(chan struct{})
	ended := make(chan struct{})

	go func() {
		defer close(ended)

		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()

		for {
			tm.Send(press("q"))

			select {
			case <-ticker.C:
			case <-done:
				return
			}
		}
	}()

	return sync.OnceFunc(func() {
		close(done)
		<-ended
	})
}

// finish waits for the program to end and returns its last host.
func finish(t *testing.T, tm *teatest.TestModel) host {
	t.Helper()

	final, ok := tm.FinalModel(t, teatest.WithFinalTimeout(testWait)).(host)
	if !ok {
		t.Fatal("the final model is not the host of the matrix")
	}

	return final
}

// assertGolden compares got with testdata/<TestName>.golden, and rewrites
// the file instead when the tests run with -update, a flag that teatest
// declares. A subtest has its file
// in the folder of its test.
func assertGolden(t *testing.T, got string) {
	t.Helper()

	name := filepath.Join("testdata", t.Name()+".golden")

	if flag.Lookup("update").Value.String() == "true" {
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			t.Fatalf("create the folder of %s: %v", name, err)
		}

		if err := os.WriteFile(name, []byte(got), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	want, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	if got != string(want) {
		t.Errorf("the frame differs from %s\ngot:\n%s\nwant:\n%s", name, got, want)
	}
}
