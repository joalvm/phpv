package screen

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/phpini"
)

// loadedFrom returns the model of a screen over opts.Service that has read
// the layers, in a terminal of 100 by 20.
func loadedFrom(t *testing.T, opts Options) model {
	t.Helper()

	m := newModel(t.Context(), opts)
	m.width, m.height = 100, 20

	next, _ := m.Update(m.load()())

	return asModel(t, next)
}

// settle runs cmd, and the commands that its messages ask for, as the
// program would, and returns the model once none is left. It leaves the
// ticks of the spinner out: they only turn it.
func settle(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()

	if cmd == nil {
		return m
	}

	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, sub := range msg {
			m = settle(t, m, sub)
		}

		return m
	case spinner.TickMsg, tea.QuitMsg, nil:
		return m
	default:
		next, again := m.Update(msg)

		return settle(t, asModel(t, next), again)
	}
}

// playAndSettle presses keys on m one after another, and settles the
// commands of each.
func playAndSettle(t *testing.T, m model, keys ...string) model {
	t.Helper()

	for _, name := range keys {
		next, cmd := m.Update(press(name))
		m = settle(t, asModel(t, next), cmd)
	}

	return m
}

// applyFixture returns a phpv folder with two builds, its service, and the
// model of an English screen over it that has read the layers.
func applyFixture(t *testing.T) (home.Home, model) {
	t.Helper()

	h, service := newService(t)

	return h, loadedFrom(t, options(t, service, i18n.English))
}

// gdOnGlobally is the pending change that turns gd on in the global layer.
func gdOnGlobally() (cellKey, pendingCell) {
	return cellKey{tab: tabExtensions, layer: globalLayer, name: "gd"}, pendingCell{state: phpini.ExtensionOn}
}

// memoryLimitIn is the pending change that gives memory_limit the value
// in the layer.
func memoryLimitIn(layer, value string) (cellKey, pendingCell) {
	return cellKey{tab: tabSettings, layer: layer, name: "memory_limit"}, pendingCell{value: &value}
}

// readTree returns every file under root by its path, with its content,
// except the lock and the run logs of the fake PHP; the DLLs and the fake
// PHP stand by their names alone.
func readTree(t *testing.T, root string) map[string]string {
	t.Helper()

	files := map[string]string{}

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Name() == ".lock" || entry.Name() == phpexectest.RunLog {
			return err
		}

		if entry.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return nil // The junction of the active version.
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		if entry.Name() == "php.exe" || filepath.Ext(path) == ".dll" {
			files[filepath.ToSlash(rel)] = ""

			return nil
		}

		data, err := os.ReadFile(path)
		files[filepath.ToSlash(rel)] = string(data)

		return err
	})
	if err != nil {
		t.Fatalf("read the files under %s: %v", root, err)
	}

	return files
}

// startupChecks returns a function that counts, since now, the startup
// checks that the fake PHP of each of minors ran.
func startupChecks(t *testing.T, h home.Home, minors ...string) func() map[string]int {
	t.Helper()

	logs := map[string]func() []string{}
	for _, minor := range minors {
		logs[minor] = phpexectest.WatchRuns(t, versionFolder(t, h, minor))
	}

	return func() map[string]int {
		counts := map[string]int{}

		for minor, runs := range logs {
			for _, args := range runs() {
				if strings.Contains(args, "echo 1;") {
					counts[minor]++
				}
			}
		}

		return counts
	}
}

func TestChanges_MakeOneChangeOfEveryTouchedLayerInOrder(t *testing.T) {
	t.Parallel()

	m := settingsScreen(t, english(t), settingsOf(), 100, 14)

	for _, change := range []struct {
		layer, name string
		tab         tab
		cell        pendingCell
	}{
		{"8.5", "xdebug", tabExtensions, pendingCell{state: phpini.ExtensionOff}},
		{globalLayer, "gd", tabExtensions, pendingCell{state: phpini.ExtensionOn}},
		{"8.4", "curl", tabExtensions, pendingCell{state: phpini.ExtensionInherit}},
		{"8.5", "pcov.enabled", tabSettings, pendingCell{value: new("1")}},
		{globalLayer, "memory_limit", tabSettings, pendingCell{value: new("1G")}},
		{"8.5", "memory_limit", tabSettings, pendingCell{}},
	} {
		m.pending[cellKey{tab: change.tab, layer: change.layer, name: change.name}] = change.cell
	}

	want := []phpini.Change{
		{Edits: []phpini.Edit{phpini.SetExtension{Name: "gd", On: true}, phpini.SetSetting{Directive: "memory_limit", Value: "1G"}}},
		{Version: "8.4", Edits: []phpini.Edit{phpini.RemoveExtension{Name: "curl"}}},
		{Version: "8.5", Edits: []phpini.Edit{
			phpini.SetExtension{Name: "xdebug", On: false},
			phpini.RemoveSetting{Directive: "memory_limit"},
			phpini.SetSetting{Directive: "pcov.enabled", Value: "1"},
		}},
	}

	if diff := cmp.Diff(want, m.changes()); diff != "" {
		t.Errorf("the changes of the pending cells (-want +got):\n%s", diff)
	}
}

func TestChanges_NothingPendingIsNoChange(t *testing.T) {
	t.Parallel()

	if got := screenOf(t, english(t), twoVersions(), 80, 12).changes(); len(got) != 0 {
		t.Errorf("the changes of no pending cell = %+v, want none", got)
	}
}

func TestApply_WritesEveryLayerOnceAndReadsAgain(t *testing.T) {
	t.Parallel()

	h, m := applyFixture(t)
	checks := startupChecks(t, h, "8.4", "8.5")

	gdKey, gd := gdOnGlobally()
	limitKey, limit := memoryLimitIn("8.5", "1G")
	m.pending[gdKey], m.pending[limitKey] = gd, limit

	m = playAndSettle(t, m, "ctrl+s")

	if diff := cmp.Diff(map[string]int{"8.4": 1, "8.5": 1}, checks()); diff != "" {
		t.Errorf("startup checks of the apply (-want +got):\n%s", diff)
	}

	if len(m.pending) != 0 || m.applying {
		t.Errorf("after the apply %d changes are pending and applying = %v, want none and false", len(m.pending), m.applying)
	}

	frame := m.View().Content
	if !strings.Contains(frame, "Applied. php.ini regenerated: 8.4, 8.5") {
		t.Errorf("the footer after the apply lacks the versions that were regenerated:\n%s", frame)
	}

	if got := cellsOf(frame, "gd"); len(got) == 0 || got[0] != "on" {
		t.Errorf("the cells of gd after the apply = %q, want on in the global layer, read from the layers again", got)
	}

	if got := cellsOf(playAndSettle(t, m, "tab").View().Content, "memory_limit"); len(got) < 3 || got[2] != "1G" {
		t.Errorf("the cells of memory_limit after the apply = %q, want 1G in the layer of 8.5", got)
	}
}

func TestApply_WithNothingPendingRegeneratesOnlyWhatDiffersAndSaysSo(t *testing.T) {
	t.Parallel()

	h, m := applyFixture(t)

	// No php.ini exists yet, so the first apply writes both.
	m = playAndSettle(t, m, "ctrl+s")
	if !strings.Contains(m.View().Content, "Applied. php.ini regenerated: 8.4, 8.5") {
		t.Errorf("the first apply over no php.ini did not regenerate both:\n%s", m.View().Content)
	}

	checks := startupChecks(t, h, "8.4", "8.5")
	m = playAndSettle(t, m, "ctrl+s")

	if got := checks(); len(got) != 0 {
		t.Errorf("an apply over matching php.ini files started PHP: checks = %v, want none", got)
	}

	if !strings.Contains(strings.Join(strings.Fields(m.View().Content), " "), "Nothing regenerated: no php.ini is missing or behind the layers") {
		t.Errorf("the footer of an apply that regenerated nothing:\n%s", m.View().Content)
	}
}

// runningApply returns a screen whose apply started with one pending
// change, and the command that runs it.
func runningApply(t *testing.T) (model, tea.Cmd) {
	t.Helper()

	_, m := applyFixture(t)
	key, change := gdOnGlobally()
	m.pending[key] = change

	next, cmd := m.Update(press("ctrl+s"))
	running := asModel(t, next)

	if !running.applying || cmd == nil {
		t.Fatalf("ctrl+s left applying = %v and the command nil = %v, want it running", running.applying, cmd == nil)
	}

	return running, cmd
}

func TestApply_ShowsTheSpinnerBesideItsTextWhileItRuns(t *testing.T) {
	t.Parallel()

	running, _ := runningApply(t)

	frame := running.View().Content
	if !strings.Contains(frame, "Applying the changes") || !strings.Contains(frame, running.spinner.View()) {
		t.Errorf("the frame of a running apply lacks the spinner and its text:\n%s", frame)
	}
}

func TestApply_TheKeysWaitWhileItRuns(t *testing.T) {
	t.Parallel()

	running, _ := runningApply(t)

	got, quit := play(t, running, "q", "q", "esc", "tab", "space", "enter", "delete", "ctrl+s", "/", "x", "?")
	if quit || got.tab != tabExtensions || !got.applying || len(got.pending) != 1 || got.showHelp || got.position().search.typing {
		t.Errorf("keys while applying quit = %v, tab = %v, pending = %d, help = %v, typing = %v; want nothing changed",
			quit, got.tab, len(got.pending), got.showHelp, got.position().search.typing)
	}

	next, _ := got.Update(tea.PasteMsg{Content: "x"})
	if asModel(t, next).edit.open || asModel(t, next).position().search.text() != "" {
		t.Error("a paste while applying changed the screen")
	}

	if _, quit := play(t, running, "ctrl+c"); !quit {
		t.Error("ctrl+c did not quit while the apply ran")
	}
}

func TestApply_TheKeysWorkAgainOnceItEnds(t *testing.T) {
	t.Parallel()

	running, cmd := runningApply(t)

	settled := settle(t, running, cmd)
	if settled.applying || len(settled.pending) != 0 {
		t.Fatalf("after the apply ended applying = %v and %d changes are pending, want false and none", settled.applying, len(settled.pending))
	}

	if got, _ := play(t, settled, "tab"); got.tab != tabSettings {
		t.Error("tab did nothing after the apply ended")
	}
}

func TestApply_CtrlSBelongsToTheInputWhileOneIsOpen(t *testing.T) {
	t.Parallel()

	m := onSettings(t)

	for _, keys := range [][]string{{"down", "enter", "ctrl+s"}, {"/", "ctrl+s"}, {"?", "ctrl+s"}} {
		got, _ := play(t, m, keys...)
		if got.applying {
			t.Errorf("ctrl+s after %v started an apply", keys)
		}
	}
}

func TestApply_ShowsTheSpinnerBesideItsTextInSpanish(t *testing.T) {
	t.Parallel()

	m := loadedModel(t, i18n.Lang("es"), []string{"8.5"}, "8.5")
	m.applying = true

	if frame := m.View().Content; !strings.Contains(frame, "Aplicando los cambios") {
		t.Errorf("the Spanish frame of a running apply lacks its text:\n%s", frame)
	}
}

func TestApply_ATeaProgramAppliesWithCtrlS(t *testing.T) {
	t.Parallel()

	h, service := newService(t)
	opts := options(t, service, i18n.English)
	tm := startProgram(t, opts, 100, 14)

	for _, name := range []string{"space", "ctrl+s"} {
		tm.Send(press(name))
	}

	// The keys come back when the layers are read again, and a key that
	// comes sooner is dropped. The terminal draws the result and the keys in
	// the order that its frames come, which a fast machine merges into one,
	// so the test sends q until the screen quits.
	waitFor(t, tm, "regenerated")

	stop := quitWhenKeysReturn(tm)
	defer stop()

	if final := finish(t, tm); len(final.pending) != 0 || final.err != nil {
		t.Errorf("after the apply %d changes are pending and the error is %v, want none and nil", len(final.pending), final.err)
	}

	layer, err := os.ReadFile(h.GlobalLayerPath())
	if err != nil || !strings.Contains(string(layer), "gd = true") {
		t.Errorf("the global layer = %q, %v; want gd on", layer, err)
	}
}
