package matrix

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
)

// loadedFrom returns the model of a screen over opts.Service that has read
// the layers, in a terminal of 100 by 20.
func loadedFrom(t *testing.T, opts Options) Model {
	t.Helper()

	m := New(t.Context(), opts)
	m.width, m.height = 100, 20

	next, _ := m.Update(m.load(false)())

	return next
}

// settle runs cmd, and the commands that its messages ask for, as the
// program would, and returns the model once none is left, with the notices
// that the matrix sent on the way. It leaves the ticks of the spinner out:
// they only turn it.
func settle(t *testing.T, m Model, cmd tea.Cmd) (Model, []NoticeMsg) {
	t.Helper()

	if cmd == nil {
		return m, nil
	}

	switch msg := cmd().(type) {
	case tea.BatchMsg:
		var notes []NoticeMsg

		for _, sub := range msg {
			var more []NoticeMsg

			m, more = settle(t, m, sub)
			notes = append(notes, more...)
		}

		return m, notes
	case spinner.TickMsg, tea.QuitMsg, nil:
		return m, nil
	case NoticeMsg:
		return m, []NoticeMsg{msg}
	case ApplyMsg:
		return settle(t, m, func() tea.Msg { return msg.Run(t.Context()) })
	default:
		next, again := m.Update(msg)
		settled, notes := settle(t, next, again)

		return settled, notes
	}
}

// playAndSettle presses keys on m one after another, and settles the
// commands of each. It returns the notices of all the keys.
func playAndSettle(t *testing.T, m Model, keys ...string) (Model, []NoticeMsg) {
	t.Helper()

	var notes []NoticeMsg

	for _, name := range keys {
		next, cmd := m.Update(press(name))

		var more []NoticeMsg

		m, more = settle(t, next, cmd)
		notes = append(notes, more...)
	}

	return m, notes
}

// applyFixture returns a phpv folder with two builds, its service, and the
// model of an English screen over it that has read the layers.
func applyFixture(t *testing.T) (home.Home, Model) {
	t.Helper()

	h, service := phpinitest.NewService(t)

	return h, loadedFrom(t, options(t, service, i18n.English))
}

// gdOnGlobally is the pending change that turns gd on in the global layer.
func gdOnGlobally() (cellKey, pendingCell) {
	return cellKey{face: Extensions, layer: globalLayer, name: "gd"}, pendingCell{state: phpini.ExtensionOn}
}

// memoryLimitIn is the pending change that gives memory_limit the value
// in the layer.
func memoryLimitIn(layer, value string) (cellKey, pendingCell) {
	return cellKey{face: Settings, layer: layer, name: "memory_limit"}, pendingCell{value: &value}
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
		logs[minor] = phpexectest.WatchRuns(t, phpinitest.VersionFolder(t, h, minor))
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
		face        Face
		cell        pendingCell
	}{
		{"8.5", "xdebug", Extensions, pendingCell{state: phpini.ExtensionOff}},
		{globalLayer, "gd", Extensions, pendingCell{state: phpini.ExtensionOn}},
		{"8.4", "curl", Extensions, pendingCell{state: phpini.ExtensionInherit}},
		{"8.5", "pcov.enabled", Settings, pendingCell{value: new("1")}},
		{globalLayer, "memory_limit", Settings, pendingCell{value: new("1G")}},
		{"8.5", "memory_limit", Settings, pendingCell{}},
	} {
		m.pending[cellKey{face: change.face, layer: change.layer, name: change.name}] = change.cell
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

	m, notes := playAndSettle(t, m, "ctrl+s")

	if diff := cmp.Diff(map[string]int{"8.4": 1, "8.5": 1}, checks()); diff != "" {
		t.Errorf("startup checks of the apply (-want +got):\n%s", diff)
	}

	if len(m.pending) != 0 || m.applying {
		t.Errorf("after the apply %d changes are pending and applying = %v, want none and false", len(m.pending), m.applying)
	}

	if got := said(t, i18n.English, notes); got != "DONE Applied. php.ini regenerated: 8.4, 8.5" {
		t.Errorf("the notice after the apply = %q, want the versions that were regenerated", got)
	}

	if got := cellsOf(m.View().Content, "gd"); len(got) == 0 || got[0] != "on" {
		t.Errorf("the cells of gd after the apply = %q, want on in the global layer, read from the layers again", got)
	}

	if got := cellsOf(m.Show(Settings).View().Content, "memory_limit"); len(got) < 3 || got[2] != "1G" {
		t.Errorf("the cells of memory_limit after the apply = %q, want 1G in the layer of 8.5", got)
	}
}

func TestApply_WithNothingPendingRegeneratesOnlyWhatDiffersAndSaysSo(t *testing.T) {
	t.Parallel()

	h, m := applyFixture(t)

	// No php.ini exists yet, so the first apply writes both.
	m, notes := playAndSettle(t, m, "ctrl+s")
	if got := said(t, i18n.English, notes); got != "DONE Applied. php.ini regenerated: 8.4, 8.5" {
		t.Errorf("the first apply over no php.ini said %q, want both versions regenerated", got)
	}

	checks := startupChecks(t, h, "8.4", "8.5")
	_, notes = playAndSettle(t, m, "ctrl+s")

	if got := checks(); len(got) != 0 {
		t.Errorf("an apply over matching php.ini files started PHP: checks = %v, want none", got)
	}

	if got := said(t, i18n.English, notes); !strings.Contains(got, "Nothing regenerated: no php.ini is missing or behind the layers") {
		t.Errorf("the notice of an apply that regenerated nothing = %q", got)
	}
}

// runningApply returns a screen whose apply started with one pending
// change, and the command that runs it.
func runningApply(t *testing.T) (Model, tea.Cmd) {
	t.Helper()

	_, m := applyFixture(t)
	key, change := gdOnGlobally()
	m.pending[key] = change

	next, cmd := m.Update(press("ctrl+s"))
	running := next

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

func TestApply_TheKeysThatMoveWorkWhileItRuns(t *testing.T) {
	t.Parallel()

	running, _ := runningApply(t)

	if moved := play(t, running, "down", "right"); moved.position().row != 1 || moved.position().col != 1 {
		t.Errorf("down and right while applying left the cursor on row %d and column %d, want 1 and 1", moved.position().row, moved.position().col)
	}
}

func TestApply_TheKeysThatChangeWaitWhileItRuns(t *testing.T) {
	t.Parallel()

	running, _ := runningApply(t)

	got := play(t, running, "esc", "space", "enter", "delete", "ctrl+s", "/", "x")
	if !got.Busy() || got.face != Extensions || !got.applying || len(got.pending) != 1 || got.position().search.typing || got.position().row != 0 || got.position().col != 0 {
		t.Errorf("keys while applying: busy = %v, tab = %v, pending = %d, typing = %v, row = %d, column = %d; want nothing changed",
			got.Busy(), got.face, len(got.pending), got.position().search.typing, got.position().row, got.position().col)
	}

	next, _ := got.Update(tea.PasteMsg{Content: "x"})
	if next.edit.open || next.position().search.text() != "" {
		t.Error("a paste while applying changed the screen")
	}
}

func TestApply_TheKeysWorkAgainOnceItEnds(t *testing.T) {
	t.Parallel()

	running, cmd := runningApply(t)

	settled, _ := settle(t, running, cmd)
	if settled.applying || settled.Busy() || len(settled.pending) != 0 {
		t.Fatalf("after the apply ended applying = %v and %d changes are pending, want false and none", settled.applying, len(settled.pending))
	}

	if got := play(t, settled, "down"); got.position().row != 1 {
		t.Error("down did nothing after the apply ended")
	}
}

func TestApply_CtrlSBelongsToTheInputWhileOneIsOpen(t *testing.T) {
	t.Parallel()

	m := onSettings(t)

	for _, keys := range [][]string{{"down", "enter", "ctrl+s"}, {"/", "ctrl+s"}} {
		got := play(t, m, keys...)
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

	h, service := phpinitest.NewService(t)
	opts := options(t, service, i18n.English)
	tm := startProgram(t, opts, 100, 14)

	for _, name := range []string{"space", "ctrl+s"} {
		tm.Send(press(name))
	}

	// The keys come back when the layers are read again, and a key that
	// comes sooner is dropped, so the test sends q until the host quits.
	stop := quitWhenKeysReturn(tm)
	defer stop()

	final := finish(t, tm)
	if len(final.matrix.pending) != 0 || final.matrix.Err() != nil {
		t.Errorf("after the apply %d changes are pending and the error is %v, want none and nil", len(final.matrix.pending), final.matrix.Err())
	}

	if last := final.notices[len(final.notices)-1]; last.Kind != Done || last.Text.Key != "screen.applied" {
		t.Errorf("the last notice of the apply = %+v, want the one of an apply that regenerated php.ini", last)
	}

	layer, err := os.ReadFile(h.GlobalLayerPath())
	if err != nil || !strings.Contains(string(layer), "gd = true") {
		t.Errorf("the global layer = %q, %v; want gd on", layer, err)
	}
}

// sent returns the messages that cmd returns, and those of the commands of
// its batches.
func sent(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	if batch, ok := cmd().(tea.BatchMsg); ok {
		var msgs []tea.Msg
		for _, inner := range batch {
			msgs = append(msgs, sent(inner)...)
		}

		return msgs
	}

	return []tea.Msg{cmd()}
}

func TestApply_TellsTheScreenWhenItWroteALayerOrAPHPIniAndOnlyThen(t *testing.T) {
	t.Parallel()

	regenerated := phpini.ApplyResult{Versions: []phpini.VersionResult{{Version: "8.5", Written: true}}}

	tests := []struct {
		name    string
		pending bool
		msg     AppliedMsg
		want    bool
	}{
		{name: "changes_that_were_written", pending: true, msg: AppliedMsg{wrote: true}, want: true},
		{name: "a_php_ini_that_was_missing", msg: AppliedMsg{Result: regenerated}, want: true},
		{name: "nothing_to_write", msg: AppliedMsg{}, want: false},
		{name: "a_rename_that_failed_after_the_layers_were_written", pending: true, msg: AppliedMsg{Err: &phpini.RenameError{Versions: []string{"8.4"}, Err: os.ErrPermission}}, want: true},
		{name: "an_error_that_wrote_nothing", pending: true, msg: AppliedMsg{Err: os.ErrPermission}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, m := applyFixture(t)
			if tc.pending {
				key, change := gdOnGlobally()
				m.pending[key] = change
			}

			m.applying = true

			_, cmd := m.Update(tc.msg)

			got := slices.ContainsFunc(sent(cmd), func(msg tea.Msg) bool {
				_, changed := msg.(ChangedMsg)

				return changed
			})
			if got != tc.want {
				t.Errorf("after the apply %+v with changes pending = %v, the matrix told the screen that it wrote = %v, want %v", tc.msg, tc.pending, got, tc.want)
			}
		})
	}
}
