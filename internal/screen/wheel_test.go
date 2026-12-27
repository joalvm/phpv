package screen

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/joalvm/phpv/internal/i18n"
)

// wheeled returns m after a step of the wheel with button, with what it asks
// run.
func wheeled(t *testing.T, m Model, button tea.MouseButton) Model {
	t.Helper()

	next, cmd := m.step(tea.MouseWheelMsg{Button: button})

	return settled(t, next, cmd)
}

// opener returns the screen on one tab, in a terminal of 80 by height.
type tabOpener struct {
	name   string
	height int
	open   func(t *testing.T, height int) Model
}

// tabsOpened returns how each of the five tabs opens with more rows than a step
// of the wheel moves.
func tabsOpened() []tabOpener {
	return []tabOpener{
		{"versions", 24, func(t *testing.T, height int) Model {
			t.Helper()

			return versionsOpen(t, newMachine(t, i18n.English, extensionsScene()), 80, height)
		}},
		{"extensions", 24, func(t *testing.T, height int) Model {
			t.Helper()

			return extensionsOpen(t, newMachine(t, i18n.English, extensionsScene()), 80, height)
		}},
		{"settings", 24, func(t *testing.T, height int) Model {
			t.Helper()

			return settingsOpen(t, newMachine(t, i18n.English, extensionsScene()), 80, height)
		}},
		{"composer", 24, func(t *testing.T, height int) Model {
			t.Helper()

			m := newMachine(t, i18n.English, approvedScene())
			writeGlobals(t, m, threeRequired, threeInstalled)

			return composerOpen(t, m, 80, height)
		}},
		{"diagnosis", 10, func(t *testing.T, height int) Model {
			t.Helper()

			f := newFixture(t, i18n.English)
			f.options.Doctor = finding(brokenReport())

			return pressed(t, f.opened(t, 80, height), "5")
		}},
	}
}

func TestWheel_AStepDoesWhatThreeArrowsDoInEveryTab(t *testing.T) {
	t.Parallel()

	for _, tab := range tabsOpened() {
		t.Run(tab.name, func(t *testing.T) {
			t.Parallel()

			m := tab.open(t, tab.height)
			start := m.View().Content
			down := wheeled(t, m, tea.MouseWheelDown)

			if got := down.View().Content; got == start {
				t.Fatalf("a step of the wheel down changes nothing:\n%s", got)
			}

			if diff := diffViews(pressed(t, m, "down", "down", "down"), down); diff != "" {
				t.Errorf("wheel down differs from down three times (-keys +wheel):\n%s", diff)
			}

			if diff := diffViews(m, wheeled(t, down, tea.MouseWheelUp)); diff != "" {
				t.Errorf("wheel up does not go back (-start +wheel):\n%s", diff)
			}

			assertStopsAtTheEnds(t, m)
		})
	}
}

// assertStopsAtTheEnds fails when the wheel moves past the first row of m, or
// past the last one.
func assertStopsAtTheEnds(t *testing.T, m Model) {
	t.Helper()

	if diff := diffViews(m, wheeled(t, m, tea.MouseWheelUp)); diff != "" {
		t.Errorf("wheel up at the top changes the screen (-start +wheel):\n%s", diff)
	}

	last := pressed(t, m, "end")
	if diff := diffViews(last, wheeled(t, last, tea.MouseWheelDown)); diff != "" {
		t.Errorf("wheel down at the bottom changes the screen (-end +wheel):\n%s", diff)
	}
}

func TestWheel_MovesWhileASearchIsTypedAndWithTheListOfKeys(t *testing.T) {
	t.Parallel()

	tabs := tabsOpened()

	for _, test := range []struct {
		name   string
		tab    tabOpener
		height int
		keys   []string
	}{
		{"a search of the extensions", tabs[1], 24, []string{"/"}},
		{"a search of composer", tabs[3], 24, []string{"/"}},
		{"the list of keys", tabs[1], 12, []string{"?"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			m := pressed(t, test.tab.open(t, test.height), test.keys...)
			down := wheeled(t, m, tea.MouseWheelDown)

			if down.View().Content == m.View().Content {
				t.Fatalf("a step of the wheel down changes nothing:\n%s", on(m))
			}

			if diff := diffViews(pressed(t, m, "down", "down", "down"), down); diff != "" {
				t.Errorf("wheel down differs from down three times (-keys +wheel):\n%s", diff)
			}
		})
	}
}

func TestWheel_DoesNothingWithAQuestionOpenOrWhileAValueIsEdited(t *testing.T) {
	t.Parallel()

	tabs := tabsOpened()

	for _, test := range []struct {
		name string
		tab  tabOpener
		keys []string
	}{
		{"a question", tabs[1], []string{"/", "g", "d", "enter", "space", "q"}},
		{"a value being edited", tabs[2], []string{"enter"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			m := pressed(t, test.tab.open(t, test.tab.height), test.keys...)

			for _, button := range []tea.MouseButton{tea.MouseWheelDown, tea.MouseWheelUp} {
				if diff := diffViews(m, wheeled(t, m, button)); diff != "" {
					t.Errorf("the wheel changes the screen (-before +wheel):\n%s", diff)
				}
			}
		})
	}
}

func TestWheel_MovesTheCursorWhileAChangeRuns(t *testing.T) {
	t.Parallel()

	d, _ := installing(t)

	next := updated(d.m, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if !next.working() {
		t.Fatalf("no change runs:\n%s", on(next))
	}

	if current, _ := next.versions.current(); current.Minor != "8.3" {
		t.Errorf("after enter on 8.6 and a step of the wheel the cursor is on %q, want 8.3", current.Minor)
	}
}

func TestWheel_AClickADragAndTheHorizontalWheelDoNothing(t *testing.T) {
	t.Parallel()

	m := tabsOpened()[1].open(t, 24)

	for _, msg := range []tea.Msg{
		tea.MouseClickMsg{Button: tea.MouseLeft, X: 4, Y: 2},
		tea.MouseClickMsg{Button: tea.MouseLeft, X: 10, Y: 8},
		tea.MouseMotionMsg{Button: tea.MouseLeft, X: 12, Y: 9},
		tea.MouseReleaseMsg{Button: tea.MouseLeft, X: 12, Y: 9},
		tea.MouseWheelMsg{Button: tea.MouseWheelLeft},
		tea.MouseWheelMsg{Button: tea.MouseWheelRight},
	} {
		if diff := diffViews(m, updated(m, msg)); diff != "" {
			t.Errorf("%T %+v changes the screen (-before +after):\n%s", msg, msg, diff)
		}
	}
}

func TestProgram_ReadsTheMouseAndGivesItBackOnExit(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)
	tm := teatest.NewTestModel(t, New(t.Context(), f.options), teatest.WithInitialTermSize(80, 24))

	var written bytes.Buffer

	teatest.WaitFor(t, io.TeeReader(tm.Output(), &written), func(out []byte) bool {
		return bytes.Contains(out, []byte("PHPV"))
	}, teatest.WithDuration(testWait))
	tm.Send(press("q"))

	if _, err := io.Copy(&written, tm.FinalOutput(t, teatest.WithFinalTimeout(testWait))); err != nil {
		t.Fatalf("read the output: %v", err)
	}

	// 1002 reports the buttons of the mouse, and h and l turn it on and off.
	out := written.String()
	if on, off := strings.LastIndex(out, "\x1b[?1002h"), strings.LastIndex(out, "\x1b[?1002l"); on < 0 || off < on {
		t.Errorf("the output does not turn the mouse on and then off: %q", out)
	}
}

// diffViews returns how what got draws differs from what want draws.
func diffViews(want, got Model) string {
	if slices.Equal(shown(want), shown(got)) {
		return ""
	}

	return on(want) + "\n----\n" + on(got)
}
