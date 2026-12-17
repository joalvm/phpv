package matrix

import (
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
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
func settingsScreen(t *testing.T, opts Options, settings phpini.SettingMatrix, width, height int) Model {
	t.Helper()

	m := New(t.Context(), opts)
	m.width, m.height = width-1, height // no line has the last column

	next, _ := m.Update(loadedMsg{extensions: twoVersions(), settings: settings})

	return next
}

// onSettings returns the model of an English screen with the settings of
// settingsOf, on the Settings tab.
func onSettings(t *testing.T) Model {
	t.Helper()

	got := settingsScreen(t, english(t), settingsOf(), 100, 14).Show(Settings)

	return got
}

// directivesOf returns the directives that frame draws a row for, in the
// order of the rows.
func directivesOf(frame string) []string {
	var names []string

	for line := range strings.SplitSeq(frame, "\n") {
		words := wordsOf(line)
		if len(words) == 0 {
			continue
		}

		switch words[0] {
		case "date.timezone", "extension_dir", "max_execution_time", "memory_limit", "pcov.enabled", "upload_max_filesize":
			names = append(names, words[0])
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
			got := settingsScreen(t, opts, settingsOf(), 80, 12).Show(Settings)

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

	if !strings.Contains(head(frame), "applies in 8.5") {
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

	got := settingsScreen(t, english(t), settings, 100, 14).Show(Settings)
	frame := got.View().Content

	if strings.Contains(frame, "applies in") {
		t.Errorf("the frame without an active version has an effective column:\n%s", frame)
	}

	if diff := cmp.Diff([]string{"512M", "·", "·"}, cellsOf(frame, "memory_limit")); diff != "" {
		t.Errorf("the cells of memory_limit without an active version (-want +got):\n%s", diff)
	}
}

func TestSettings_ShowsAnEmptyValueAsTwoQuotesAndALongOneAsFarAsItFits(t *testing.T) {
	t.Parallel()

	const long = "E_ALL&~E_DEPRECATED&~E_STRICT&~E_USER_DEPRECATED"

	settings := phpini.SettingMatrix{
		Versions: []string{"8.5"},
		Settings: []phpini.SettingRow{
			{Directive: "date.timezone", Global: new(""), Layers: map[string]*string{"8.5": nil}, Known: true},
			{Directive: "error_reporting", Global: new(long), Layers: map[string]*string{"8.5": nil}, Known: true},
		},
	}

	tests := []struct {
		width int
		want  string
	}{
		{width: 100, want: long},
		{width: 60, want: "E_ALL&~E_DEPRECATED&~E_S…"},
	}

	for _, test := range tests {
		t.Run(strconv.Itoa(test.width), func(t *testing.T) {
			t.Parallel()

			frame := settingsScreen(t, english(t), settings, test.width, 14).Show(Settings).View().Content

			if diff := cmp.Diff([]string{`""`, "·"}, cellsOf(frame, "date.timezone")); diff != "" {
				t.Errorf("the cells of date.timezone (-want +got):\n%s", diff)
			}

			if diff := cmp.Diff([]string{test.want, "·"}, cellsOf(frame, "error_reporting")); diff != "" {
				t.Errorf("the cells of error_reporting (-want +got):\n%s", diff)
			}
		})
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

			got := play(t, onSettings(t), test.keys...)
			if diff := cmp.Diff(test.want, directivesOf(got.View().Content)); diff != "" {
				t.Errorf("the rows after %v (-want +got):\n%s", test.keys, diff)
			}
		})
	}
}

func TestSettings_AnEditedRowStaysWhenTheSearchThatAddedItIsCleared(t *testing.T) {
	t.Parallel()

	got := play(t, onSettings(t), "/", "u", "p", "l", "enter", "enter", "1", "G", "enter", "esc")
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

			got := play(t, onSettings(t), test.keys...)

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

	got := play(t, settingsScreen(t, english(t), settingsOf(), 100, 14), "enter", "x", "delete")
	if got.edit.open || len(got.pending) != 0 {
		t.Errorf("enter and delete on Extensions opened an edit = %v and made %d changes, want neither", got.edit.open, len(got.pending))
	}
}

func TestSettings_EscDropsThePendingChangesOfBothTabs(t *testing.T) {
	t.Parallel()

	got := play(t, onSettings(t), "down", "delete")
	got = play(t, got.Show(Extensions), "space")

	if len(got.pending) != 2 {
		t.Fatalf("a change on each tab left %d pending, want 2", len(got.pending))
	}

	if got = play(t, got, "esc"); len(got.pending) != 0 {
		t.Errorf("esc left %d pending changes, want none", len(got.pending))
	}
}

func TestSettings_TheCursorMovesAcrossTheColumnsOfSettings(t *testing.T) {
	t.Parallel()

	got := play(t, onSettings(t), "right", "right", "right", "right", "down", "down", "down", "down")
	if pos := got.position(); pos.col != 2 || pos.row != 2 {
		t.Errorf("the cursor is on row %d, column %d, want row 2, column 2: the effective column is no place for it", pos.row, pos.col)
	}
}

func TestSettings_TheRowsFollowTheOrderThatTheFilesOfTheLayersWriteThem(t *testing.T) {
	t.Parallel()

	both := map[string]*string{"8.4": nil, "8.5": nil}
	settings := phpini.SettingMatrix{
		Versions:         []string{"8.4", "8.5"},
		EffectiveVersion: new("8.5"),
		Settings: []phpini.SettingRow{
			{Directive: "date.timezone", Global: new("America/Lima"), Layers: both, Order: 4, Known: true},
			{Directive: "max_execution_time", Global: new("120"), Layers: both, Order: 1, Known: true},
			{Directive: "memory_limit", Global: new("-1"), Layers: both, Order: 0, Known: true},
			{Directive: "upload_max_filesize", Layers: map[string]*string{"8.4": new("2M"), "8.5": nil}, Order: 5, Known: true},
			{Directive: "extension_dir", Layers: map[string]*string{"8.4": nil, "8.5": new("ext")}, Order: 6, Known: true},
			{Directive: "pcov.enabled", Layers: map[string]*string{"8.4": nil, "8.5": new("0")}, Order: 6},
		},
	}

	got := settingsScreen(t, english(t), settings, 100, 20).Show(Settings)

	want := []string{"memory_limit", "max_execution_time", "date.timezone", "upload_max_filesize", "extension_dir", "pcov.enabled"}
	if diff := cmp.Diff(want, directivesOf(got.View().Content)); diff != "" {
		t.Errorf("the rows of the Settings tab (-want +got):\n%s", diff)
	}
}

func TestSettings_TheValueThatAppliesIsStrongAndTheOthersAreNot(t *testing.T) {
	t.Parallel()

	got := settingsScreen(t, withColor(t), settingsOf(), 100, 14).Show(Settings)

	for line := range strings.SplitSeq(got.View().Content, "\n") {
		if !strings.Contains(line, "memory_limit") {
			continue
		}

		if want := console.Paint(console.ToneStrong, "512M"); !strings.HasSuffix(line, want) {
			t.Errorf("the line of memory_limit is %q, want it to end with its value in strong", line)
		}

		if strings.Count(line, console.Paint(console.ToneStrong, "512M")) != 1 {
			t.Errorf("the line of memory_limit is %q, want the value of the global layer plain", line)
		}
	}
}
