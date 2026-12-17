package matrix

import (
	"context"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// The states of an extension in a layer, shortened for the tables.
const (
	on      = phpini.ExtensionOn
	off     = phpini.ExtensionOff
	inherit = phpini.ExtensionInherit
)

// extRow returns the row of an extension that the global layer says global
// about and each version layer says what layers has, for versions that all
// have the DLL except those of lacking.
func extRow(name string, global phpini.ExtensionState, layers map[string]phpini.ExtensionState, lacking ...string) phpini.ExtensionRow {
	row := phpini.ExtensionRow{
		Name:      name,
		Global:    global,
		Layers:    map[string]phpini.ExtensionState{},
		Effective: map[string]phpini.EffectiveState{},
	}

	for version := range layers {
		row.Layers[version] = layers[version]
		row.Effective[version] = phpini.EffectiveOn
	}

	for _, version := range lacking {
		row.Effective[version] = phpini.EffectiveMissing
	}

	return row
}

// twoVersions is the extensions of two versions: curl and gd, on in the
// global layer, which 8.4 turns gd off in; pcov, that 8.4 lacks; and xdebug,
// which every layer leaves alone.
func twoVersions() phpini.ExtensionMatrix {
	both := func(a, b phpini.ExtensionState) map[string]phpini.ExtensionState {
		return map[string]phpini.ExtensionState{"8.4": a, "8.5": b}
	}

	return phpini.ExtensionMatrix{
		Versions: []string{"8.4", "8.5"},
		Extensions: []phpini.ExtensionRow{
			extRow("curl", on, both(inherit, inherit)),
			extRow("gd", on, both(off, inherit)),
			extRow("pcov", inherit, both(inherit, inherit), "8.4"),
			extRow("xdebug", inherit, both(inherit, inherit)),
		},
	}
}

// screenOf returns the model of a screen with opts that has read matrix,
// in a terminal of width by height.
func screenOf(t *testing.T, opts Options, matrix phpini.ExtensionMatrix, width, height int) Model {
	t.Helper()

	m := New(context.Background(), opts)
	m.width, m.height = width-1, height // no line has the last column

	next, _ := m.Update(loadedMsg{extensions: matrix, settings: phpini.SettingMatrix{Versions: matrix.Versions}})

	return next
}

// english returns the options of a screen in English, with color off.
func english(t *testing.T) Options {
	t.Helper()

	return Options{Translator: translator(t, i18n.English)}
}

// wordsOf returns the words of a row as the tests read them: the mark of the
// cursor is not one, and the mark of a changed cell is part of its cell, as in
// off*, so what a test expects does not depend on where the drawing puts them.
func wordsOf(line string) []string {
	var words []string

	for _, field := range strings.Fields(line) {
		switch {
		case field == rowCursor:
		case field == pendingMark && len(words) > 0:
			words[len(words)-1] += pendingMark
		default:
			words = append(words, field)
		}
	}

	return words
}

// cellsOf returns the cells of the row of name in frame, or nil when the frame
// has no such row.
func cellsOf(frame, name string) []string {
	for line := range strings.SplitSeq(frame, "\n") {
		if words := wordsOf(line); len(words) > 0 && words[0] == name {
			return words[1:]
		}
	}

	return nil
}

func TestExtensions_SpaceCyclesACell(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		keys        []string
		row         string
		want        []string
		wantPending int
	}{
		{"global_on_goes_off", []string{"space"}, "curl", []string{"off*", "·", "·"}, 1},
		{"then_inherit", []string{"space", "space"}, "curl", []string{"·*", "·", "·"}, 1},
		{"then_on_again_which_is_no_change", []string{"space", "space", "space"}, "curl", []string{"on", "·", "·"}, 0},
		{"global_inherit_goes_on", []string{"down", "down", "down", "space"}, "xdebug", []string{"on*", "·", "·"}, 1},
		{"a_version_with_its_dll_cycles_on_off_inherit", []string{"right", "space"}, "curl", []string{"on", "on*", "·"}, 1},
		{"then_off", []string{"right", "space", "space"}, "curl", []string{"on", "off*", "·"}, 1},
		{"a_version_layer_that_says_off_goes_inherit", []string{"down", "right", "space"}, "gd", []string{"on", "·*", "·"}, 1},
		{"a_version_without_its_dll_goes_off_first", []string{"down", "down", "right", "space"}, "pcov", []string{"·", "off*", "·"}, 1},
		{"then_inherit_which_reads_missing", []string{"down", "down", "right", "space", "space"}, "pcov", []string{"·", "missing", "·"}, 0},
		{"then_off_again", []string{"down", "down", "right", "space", "space", "space"}, "pcov", []string{"·", "off*", "·"}, 1},
		{"a_global_cell_turns_on_what_a_version_lacks", []string{"down", "down", "space"}, "pcov", []string{"on*", "missing", "·"}, 1},
		{"two_cells_are_two_changes", []string{"space", "right", "right", "space"}, "curl", []string{"off*", "·", "on*"}, 2},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := play(t, screenOf(t, english(t), twoVersions(), 80, 12), test.keys...)

			if diff := cmp.Diff(test.want, cellsOf(got.View().Content, test.row)); diff != "" {
				t.Errorf("the row %s after %v (-want +got):\n%s", test.row, test.keys, diff)
			}

			if len(got.pending) != test.wantPending {
				t.Errorf("after %v there are %d pending changes, want %d", test.keys, len(got.pending), test.wantPending)
			}
		})
	}
}

func TestExtensions_AMissingCellWhoseLayerSaysOffReadsOff(t *testing.T) {
	t.Parallel()

	matrix := phpini.ExtensionMatrix{
		Versions: []string{"8.4"},
		Extensions: []phpini.ExtensionRow{
			extRow("intl", on, map[string]phpini.ExtensionState{"8.4": off}, "8.4"),
			extRow("pcov", on, map[string]phpini.ExtensionState{"8.4": on}, "8.4"),
		},
	}

	frame := screenOf(t, english(t), matrix, 80, 12).View().Content

	for name, want := range map[string]string{"intl": "off", "pcov": "missing"} {
		if got := cellsOf(frame, name); len(got) != 2 || got[1] != want {
			t.Errorf("the cell of %s in 8.4 is %v, want %s", name, got, want)
		}
	}
}

func TestExtensions_EscDropsEveryPendingChange(t *testing.T) {
	t.Parallel()

	got := play(t, screenOf(t, english(t), twoVersions(), 80, 12), "space", "right", "space", "esc")

	if len(got.pending) != 0 {
		t.Errorf("after esc there are %d pending changes, want none", len(got.pending))
	}

	if cells := cellsOf(got.View().Content, "curl"); strings.Contains(strings.Join(cells, " "), "*") {
		t.Errorf("after esc the row of curl is %v, want no mark", cells)
	}
}

func TestExtensions_ThePendingChangesAreCountedForTheScreenToShow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		lang i18n.Lang
		keys []string
		want string
	}{
		{"none_pending_shows_no_count", i18n.English, nil, ""},
		{"one_pending", i18n.English, []string{"space"}, "1 change not saved"},
		{"two_pending", i18n.English, []string{"space", "right", "space"}, "2 changes not saved"},
		{"one_pending_in_spanish", "es", []string{"space"}, "1 cambio sin guardar"},
		{"two_pending_in_spanish", "es", []string{"space", "right", "space"}, "2 cambios sin guardar"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := play(t, screenOf(t, Options{Translator: translator(t, test.lang)}, twoVersions(), 120, 12), test.keys...)

			if text := got.PendingText(); text != test.want {
				t.Errorf("the count of changes after %v is %q, want %q", test.keys, text, test.want)
			}

			if body := strings.Join(got.Body(), "\n"); strings.Contains(body, test.want) && test.want != "" {
				t.Errorf("the body holds the count, which is the screen's to show:\n%s", body)
			}
		})
	}
}

func TestExtensions_SpaceOnTheSettingsTabLeavesItAlone(t *testing.T) {
	t.Parallel()

	got := play(t, screenOf(t, english(t), twoVersions(), 80, 12).Show(Settings), "space")
	if len(got.pending) != 0 {
		t.Errorf("space on the Settings tab made %d pending changes, want none", len(got.pending))
	}
}

// withColor returns the options of a screen in English with color on.
func withColor(t *testing.T) Options {
	t.Helper()

	opts := english(t)
	opts.Color = true

	return opts
}

// shown returns frame with each escape character spelled out, so that a
// golden file shows the sequences that paint it.
func shown(frame string) string {
	return strings.ReplaceAll(frame, "\x1b", "<ESC>")
}

func TestExtensions_ShowsEachStateInItsTone(t *testing.T) {
	t.Parallel()

	got := play(t, screenOf(t, withColor(t), twoVersions(), 80, 12), "space", "down", "down", "right", "space")

	assertGolden(t, shown(got.View().Content))
}

func TestExtensions_ShowsEveryWordAndMarkWithoutColor(t *testing.T) {
	t.Parallel()

	keys := []string{"space", "down", "down", "right", "space"}
	plain := play(t, screenOf(t, english(t), twoVersions(), 80, 12), keys...)
	painted := play(t, screenOf(t, withColor(t), twoVersions(), 80, 12), keys...)

	if got := plain.View().Content; strings.Contains(got, "\x1b") {
		t.Errorf("the frame without color holds an escape sequence:\n%q", got)
	}

	if got, want := stripColor(painted.View().Content), plain.View().Content; got != want {
		t.Errorf("the frame with color, stripped, differs from the one without (-without +with):\n%s\n%s", want, got)
	}

	assertGolden(t, plain.View().Content)
}
