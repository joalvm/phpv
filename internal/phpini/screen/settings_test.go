package screen

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// settingsOf is the settings of two versions, 8.5 being the active one:
// memory_limit in the global layer, max_execution_time in the layer of 8.5,
// pcov.enabled, which no installed PHP knows, in the layer of 8.5 too, and
// upload_max_filesize and extension_dir, that no layer sets.
func settingsOf() phpini.SettingMatrix {
	none := map[string]*string{"8.4": nil, "8.5": nil}

	return phpini.SettingMatrix{
		Versions:         []string{"8.4", "8.5"},
		EffectiveVersion: new("8.5"),
		Settings: []phpini.SettingRow{
			{Directive: "extension_dir", Layers: none, Effective: new("ext"), Known: true},
			{Directive: "max_execution_time", Layers: map[string]*string{"8.4": nil, "8.5": new("120")}, Effective: new("120"), Known: true},
			{Directive: "memory_limit", Global: new("512M"), Layers: none, Effective: new("512M"), Known: true},
			{Directive: "pcov.enabled", Layers: map[string]*string{"8.4": nil, "8.5": new("0")}},
			{Directive: "upload_max_filesize", Layers: none, Effective: new("2M"), Known: true},
		},
	}
}

// settingsScreen returns the model of a screen with opts that has read
// settings and the extensions of two versions, in a terminal of width by
// height.
func settingsScreen(t *testing.T, opts Options, settings phpini.SettingMatrix, width, height int) model {
	t.Helper()

	m := newModel(t.Context(), opts)
	m.width, m.height = width, height

	next, _ := m.Update(loadedMsg{extensions: twoVersions(), settings: settings})

	return asModel(t, next)
}

// onSettings returns the model of an English screen with the settings of
// settingsOf, on the Settings tab.
func onSettings(t *testing.T) model {
	t.Helper()

	got, _ := play(t, settingsScreen(t, english(t), settingsOf(), 100, 14), "tab")

	return got
}

// directivesOf returns the directives that frame draws a row for, in the
// order of the rows.
func directivesOf(frame string) []string {
	var names []string

	for line := range strings.SplitSeq(frame, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}

		switch fields[0] {
		case "extension_dir", "max_execution_time", "memory_limit", "pcov.enabled", "upload_max_filesize":
			names = append(names, fields[0])
		}
	}

	return names
}

func TestSettings_ShowsTheDirectivesThatALayerSetsAgainstEveryLayer(t *testing.T) {
	t.Parallel()

	for _, lang := range []i18n.Lang{i18n.English, "es"} {
		t.Run(string(lang), func(t *testing.T) {
			t.Parallel()

			opts := Options{Translator: translator(t, lang)}
			got, _ := play(t, settingsScreen(t, opts, settingsOf(), 80, 12), "tab")

			assertGolden(t, got.View().Content)
		})
	}
}

func TestSettings_ListsOnlyTheRowsALayerSetsAndTheEffectiveValueOfEach(t *testing.T) {
	t.Parallel()

	frame := onSettings(t).View().Content

	if diff := cmp.Diff([]string{"max_execution_time", "memory_limit", "pcov.enabled"}, directivesOf(frame)); diff != "" {
		t.Errorf("the rows of the Settings tab (-want +got):\n%s", diff)
	}

	rows := map[string][]string{
		"max_execution_time": {"·", "·", "120", "120"},
		"memory_limit":       {"512M", "·", "·", "512M"},
		"pcov.enabled":       {"·", "·", "0", "·"},
	}

	for name, want := range rows {
		if diff := cmp.Diff(want, cellsOf(frame, name)); diff != "" {
			t.Errorf("the cells of %s (-want +got):\n%s", name, diff)
		}
	}

	if !strings.Contains(head(frame), "effective 8.5") {
		t.Errorf("the head lacks the effective column:\n%s", frame)
	}
}

func TestSettings_WithNoActiveVersionThereIsNoEffectiveColumn(t *testing.T) {
	t.Parallel()

	settings := settingsOf()
	settings.EffectiveVersion = nil

	for i := range settings.Settings {
		settings.Settings[i].Effective = nil
	}

	got, _ := play(t, settingsScreen(t, english(t), settings, 100, 14), "tab")
	frame := got.View().Content

	if strings.Contains(frame, "effective") {
		t.Errorf("the frame without an active version has an effective column:\n%s", frame)
	}

	if diff := cmp.Diff([]string{"512M", "·", "·"}, cellsOf(frame, "memory_limit")); diff != "" {
		t.Errorf("the cells of memory_limit without an active version (-want +got):\n%s", diff)
	}
}

func TestSettings_ShowsAnEmptyValueAsTwoQuotesAndClipsALongOne(t *testing.T) {
	t.Parallel()

	settings := phpini.SettingMatrix{
		Versions: []string{"8.5"},
		Settings: []phpini.SettingRow{
			{Directive: "date.timezone", Global: new(""), Layers: map[string]*string{"8.5": nil}, Known: true},
			{Directive: "error_reporting", Global: new("abcdefghijklmnopqrstuvwxyz"), Layers: map[string]*string{"8.5": nil}, Known: true},
		},
	}

	got, _ := play(t, settingsScreen(t, english(t), settings, 100, 14), "tab")
	frame := got.View().Content

	if diff := cmp.Diff([]string{`""`, "·"}, cellsOf(frame, "date.timezone")); diff != "" {
		t.Errorf("the cells of date.timezone (-want +got):\n%s", diff)
	}

	if cells := cellsOf(frame, "error_reporting"); len(cells) != 2 || !strings.HasSuffix(cells[0], "…") || len([]rune(cells[0])) != maxCellText {
		t.Errorf("the cells of error_reporting = %q, want the first clipped to %d characters with a …", cells, maxCellText)
	}
}

func TestSettings_TheSearchAddsTheDirectivesThatNoLayerSets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		keys []string
		want []string
	}{
		{"a_name_that_holds_the_text_is_added", []string{"/", "u", "p", "l"}, []string{"upload_max_filesize"}},
		{"a_row_that_a_layer_sets_stays_when_it_matches", []string{"/", "m", "e"}, []string{"max_execution_time", "memory_limit"}},
		{"a_row_that_a_layer_sets_goes_when_it_does_not", []string{"/", "e", "x", "t"}, []string{"extension_dir"}},
		{"it_ignores_case", []string{"/", "U", "P", "L"}, []string{"upload_max_filesize"}},
		{"enter_keeps_the_added_row", []string{"/", "u", "p", "l", "enter"}, []string{"upload_max_filesize"}},
		{"esc_takes_the_added_row_away", []string{"/", "u", "p", "l", "enter", "esc"}, []string{"max_execution_time", "memory_limit", "pcov.enabled"}},
		{"no_name_matches", []string{"/", "z", "z"}, nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, _ := play(t, onSettings(t), test.keys...)
			if diff := cmp.Diff(test.want, directivesOf(got.View().Content)); diff != "" {
				t.Errorf("the rows after %v (-want +got):\n%s", test.keys, diff)
			}
		})
	}
}

func TestSettings_AnEditedRowStaysWhenTheSearchThatAddedItIsCleared(t *testing.T) {
	t.Parallel()

	got, _ := play(t, onSettings(t), "/", "u", "p", "l", "enter", "enter", "1", "G", "enter", "esc")
	if diff := cmp.Diff([]string{"max_execution_time", "memory_limit", "pcov.enabled", "upload_max_filesize"}, directivesOf(got.View().Content)); diff != "" {
		t.Errorf("the rows after a value was kept and the search cleared (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]string{"1G*", "·", "·", "2M"}, cellsOf(got.View().Content, "upload_max_filesize")); diff != "" {
		t.Errorf("the cells of upload_max_filesize (-want +got):\n%s", diff)
	}
}

func TestSettings_DeleteMakesACellInherit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		keys        []string
		row         string
		want        []string
		wantPending int
	}{
		{"a_global_value_goes_inherit", []string{"down", "delete"}, "memory_limit", []string{"·*", "·", "·", "512M"}, 1},
		{"a_version_value_goes_inherit", []string{"right", "right", "delete"}, "max_execution_time", []string{"·", "·", "·*", "120"}, 1},
		{"a_cell_that_inherits_has_nothing_to_change", []string{"delete"}, "max_execution_time", []string{"·", "·", "120", "120"}, 0},
		{"a_second_delete_is_the_same_change", []string{"down", "delete", "delete"}, "memory_limit", []string{"·*", "·", "·", "512M"}, 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, _ := play(t, onSettings(t), test.keys...)

			if diff := cmp.Diff(test.want, cellsOf(got.View().Content, test.row)); diff != "" {
				t.Errorf("the cells of %s after %v (-want +got):\n%s", test.row, test.keys, diff)
			}

			if len(got.pending) != test.wantPending {
				t.Errorf("after %v there are %d pending changes, want %d", test.keys, len(got.pending), test.wantPending)
			}
		})
	}
}

func TestSettings_EnterAndDeleteDoNothingOnExtensions(t *testing.T) {
	t.Parallel()

	got, _ := play(t, settingsScreen(t, english(t), settingsOf(), 100, 14), "enter", "x", "delete")
	if got.edit.open || len(got.pending) != 0 {
		t.Errorf("enter and delete on Extensions opened an edit = %v and made %d changes, want neither", got.edit.open, len(got.pending))
	}
}

func TestSettings_EscDropsThePendingChangesOfBothTabs(t *testing.T) {
	t.Parallel()

	got, _ := play(t, onSettings(t), "down", "delete", "tab", "space")
	if len(got.pending) != 2 {
		t.Fatalf("a change on each tab left %d pending, want 2", len(got.pending))
	}

	if got, _ = play(t, got, "esc"); len(got.pending) != 0 {
		t.Errorf("esc left %d pending changes, want none", len(got.pending))
	}
}

func TestSettings_TheCursorMovesAcrossTheColumnsOfSettings(t *testing.T) {
	t.Parallel()

	got, _ := play(t, onSettings(t), "right", "right", "right", "right", "down", "down", "down", "down")
	if pos := got.position(); pos.col != 2 || pos.row != 2 {
		t.Errorf("the cursor is on row %d, column %d, want row 2, column 2: the effective column is no place for it", pos.row, pos.col)
	}
}
