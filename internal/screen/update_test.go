package screen

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/screen/matrix"
)

// on returns the screen of f opened on tab.
func (f fixture) on(t *testing.T, tab Tab) Model {
	t.Helper()

	f.options.Open = tab

	return f.opened(t, 80, 24)
}

// withGlobalLayer writes the global layer of f, so the Settings tab has a row.
func (f fixture) withGlobalLayer(t *testing.T, layer string) {
	t.Helper()

	if err := os.MkdirAll(f.home.ConfigDir(), 0o750); err != nil {
		t.Fatalf("create the config folder: %v", err)
	}

	if err := os.WriteFile(f.home.GlobalLayerPath(), []byte(layer), 0o600); err != nil {
		t.Fatalf("write the global layer: %v", err)
	}
}

// text returns what the screen draws, in one string.
func text(m Model) string {
	return strings.Join(shown(m), "\n")
}

func TestUpdate_TabAndShiftTabGoAroundBothEnds(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)

	tests := []struct {
		from           Tab
		next, previous Tab
	}{
		{Project, Versions, Diagnosis},
		{Versions, Extensions, Project},
		{Extensions, Settings, Versions},
		{Settings, Diagnosis, Extensions},
		{Diagnosis, Project, Settings},
	}

	for _, test := range tests {
		for key, want := range map[string]Tab{"tab": test.next, "shift+tab": test.previous} {
			t.Run(fmt.Sprintf("%d_%s", test.from, key), func(t *testing.T) {
				t.Parallel()

				if got := pressed(t, f.on(t, test.from), key).tab; got != want {
					t.Errorf("%s on tab %d went to tab %d, want tab %d", key, test.from, got, want)
				}
			})
		}
	}
}

func TestUpdate_ANumberGoesToItsTabAndNoOtherNumberDoesAnything(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)

	for _, test := range []struct {
		key  string
		want Tab
	}{
		{"1", Project}, {"2", Versions}, {"3", Extensions}, {"4", Settings}, {"5", Diagnosis},
		{"6", Settings}, {"0", Settings},
	} {
		t.Run(test.key, func(t *testing.T) {
			t.Parallel()

			if got := pressed(t, f.on(t, Settings), test.key).tab; got != test.want {
				t.Errorf("%s on tab %d went to tab %d, want tab %d", test.key, Settings, got, test.want)
			}
		})
	}
}

func TestUpdate_WhileTypingEveryKeyGoesToTheText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		layer  string
		tab    Tab
		starts []string
	}{
		{"a search", "", Extensions, []string{"/"}},
		{"a cell", "[settings]\nmemory_limit = \"512M\"\n", Settings, []string{"enter"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t, i18n.English)
			f.withGlobalLayer(t, test.layer)

			m := pressed(t, f.on(t, test.tab), test.starts...)
			if !m.typing() {
				t.Fatalf("%v did not start the typing", test.starts)
			}

			for _, name := range []string{"5", "q", "?", "tab"} {
				next, cmd := m.step(press(name))
				m = next

				if quits(cmd) || m.tab != test.tab || m.help || !m.typing() {
					t.Fatalf("%s while typing: quits = %v, tab = %d, help = %v, typing = %v, want the key in the text", name, quits(cmd), m.tab, m.help, m.typing())
				}
			}

			if got := text(m); !strings.Contains(got, "5q?") {
				t.Errorf("the typed 5, q and ? are not in the text:\n%s", got)
			}
		})
	}
}

func TestQuit_QLeavesAtOnceWhenNothingWaits(t *testing.T) {
	t.Parallel()

	_, cmd := newFixture(t, i18n.English).on(t, Extensions).step(press("q"))
	if !quits(cmd) {
		t.Error("q with no pending change did not quit")
	}
}

func TestQuit_CtrlCLeavesAtOnceWithPendingChangesAndWhileAsking(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)

	for name, keys := range map[string][]string{"pending": {"space"}, "asking": {"space", "q"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, cmd := pressed(t, f.on(t, Extensions), keys...).step(press("ctrl+c"))
			if !quits(cmd) {
				t.Error("ctrl+c did not quit")
			}
		})
	}
}

func TestHelp_OnlyItsKeysAndQDoAnythingWhileItIsOpen(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)

	m := pressed(t, f.on(t, Extensions), "?")
	if !m.help {
		t.Fatal("? did not open the list of keys")
	}

	if got := pressed(t, m, "5", "tab", "space", "x"); !got.help || got.tab != Extensions || got.pending() != 0 {
		t.Errorf("a key changed what the list hides: help = %v, tab = %d, pending = %d", got.help, got.tab, got.pending())
	}

	for _, name := range []string{"?", "esc"} {
		if got := pressed(t, m, name); got.help {
			t.Errorf("%s did not close the list of keys", name)
		}
	}

	if _, cmd := m.step(press("q")); !quits(cmd) {
		t.Error("q did not quit from the list of keys")
	}
}

func TestApply_CtrlSAppliesThePendingChangesOfBothTabsInOneStep(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)

	m := pressed(t, f.on(t, Extensions), "space", "4", "ctrl+s")
	if got := m.pending(); got != 0 {
		t.Errorf("ctrl+s on the other tab left %d changes pending, want 0", got)
	}

	if got := text(m); !strings.Contains(got, "DONE") {
		t.Errorf("the result of the apply is not on the screen:\n%s", got)
	}
}

func TestApply_WhileTheChangesAreAppliedOnlyTheKeysThatMoveDoAnything(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)

	m, cmd := pressed(t, f.on(t, Extensions), "space").step(press("ctrl+s"))
	if !m.working() {
		t.Fatal("ctrl+s did not start to apply")
	}

	if after, _ := m.step(press("5")); after.tab != Diagnosis {
		t.Error("5 while applying did not open Diagnosis")
	}

	if after, _ := m.step(press("?")); !after.help {
		t.Error("? while applying did not list the keys")
	}

	if after, _ := m.step(press("space")); after.pending() != 1 {
		t.Errorf("pending after space while applying = %d, want the 1 that is being applied", after.pending())
	}

	if _, again := m.step(press("ctrl+c")); !quits(again) {
		t.Error("ctrl+c did not quit while applying")
	}

	if done := settled(t, m, cmd); done.working() || done.pending() != 0 {
		t.Errorf("the apply did not end: working = %v, pending = %d", done.working(), done.pending())
	}
}

func TestUpdate_AFailedReadEndsTheScreenWithItsError(t *testing.T) {
	t.Parallel()

	failure := fmt.Errorf("read: %w", os.ErrNotExist)

	next, cmd := newFixture(t, i18n.English).on(t, Extensions).step(matrix.FailedMsg{Err: failure})
	if !quits(cmd) || !errors.Is(next.err, failure) {
		t.Errorf("a failed read: quits = %v, error = %v, want a quit with %v", quits(cmd), next.err, failure)
	}
}

func TestUpdate_AnInterruptQuits(t *testing.T) {
	t.Parallel()

	if _, cmd := newFixture(t, i18n.English).on(t, Extensions).step(tea.InterruptMsg{}); !quits(cmd) {
		t.Error("an interrupt did not quit")
	}
}

func TestApply_QAsksAndStopsItBeforeAnythingIsWritten(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())

	// The changes wait for the lock, which another phpv holds.
	lock, err := m.home.Lock(t.Context())
	if err != nil {
		t.Fatalf("take the lock: %v", err)
	}

	defer func() { _ = lock.Release() }()

	d := driven(t, pressed(t, m.opened(t, 80, 24), "space"), nil)

	d.press("ctrl+s")
	d.until(func(m Model) bool { return m.work.job != nil })

	d.press("q")
	mustSay(t, d.m, "¿Salir y cancelar")

	d.press("s")
	d.until(func(m Model) bool { return !m.working() && asking(m) })

	mustSay(t, d.m, "1 cambio sin guardar")
}

func TestQuit_WaitsForTheLayersThatAnApplyWroteToBeRead(t *testing.T) {
	t.Parallel()

	m, cmd := pressed(t, newFixture(t, i18n.English).on(t, Extensions), "space").step(press("ctrl+s"))

	left, quit := m.step(press("q"))
	if quits(quit) || !left.leaving {
		t.Fatalf("q before the apply began: quits = %v and leaving = %v, want it to wait", quits(quit), left.leaving)
	}

	if done := settled(t, left, cmd); done.leaving || done.pending() != 0 {
		t.Errorf("after the apply leaving = %v and pending = %d, want the screen gone with nothing lost", done.leaving, done.pending())
	}
}

func TestQuit_AChangeThatWasStoppedLeavesTheScreenOnceItsEndIsHeard(t *testing.T) {
	t.Parallel()

	m := newFixture(t, i18n.English).on(t, Extensions)
	m.work.job = newJob(t.Context(), 80)

	stopped, cmd := m.step(stoppedMsg{})
	if quits(cmd) || asking(stopped) {
		t.Fatalf("before the end of the change is heard: quits = %v and asking = %v, want the screen to wait", quits(cmd), asking(stopped))
	}

	if _, cmd := stopped.step(finishedMsg{job: m.work.job, err: context.Canceled}); !quits(cmd) {
		t.Error("the screen did not quit at the end of the change that the user stopped")
	}
}
