package matrix

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// noteRow returns the row of an extension that the global layer says global
// about, with what each of the versions 8.4 and 8.5 does with it.
func noteRow(name string, global phpini.ExtensionState, v84, v85 phpini.EffectiveState) phpini.ExtensionRow {
	return phpini.ExtensionRow{
		Name:      name,
		Global:    global,
		Layers:    map[string]phpini.ExtensionState{"8.4": inherit, "8.5": inherit},
		Effective: map[string]phpini.EffectiveState{"8.4": v84, "8.5": v85},
	}
}

// noteScreen returns a screen in lang with the cursor on the row of name,
// that has read the rows, and knows project.
func noteScreen(t *testing.T, lang i18n.Lang, project Project, rows ...phpini.ExtensionRow) Model {
	t.Helper()

	matrix := phpini.ExtensionMatrix{Versions: []string{"8.4", "8.5"}, Extensions: rows}

	return screenOf(t, Options{Translator: translator(t, lang)}, matrix, 100, 20).Know(project)
}

func TestNote_AnExtensionSaysWhoAsksForItAndWhatTheVersionsDoInAnotherWay(t *testing.T) {
	t.Parallel()

	asked := Project{Present: true, Asked: map[string][]string{"gd": {"phpoffice/phpspreadsheet"}, "curl": {"laravel/framework", "guzzlehttp/guzzle"}}}

	tests := []struct {
		name    string
		lang    i18n.Lang
		project Project
		row     phpini.ExtensionRow
		want    string
	}{
		{"one_asker_and_a_version_that_turns_it_off", i18n.English, asked, noteRow("gd", on, phpini.EffectiveOff, phpini.EffectiveOn), "phpoffice/phpspreadsheet asks for it. PHP 8.4 has it off."},
		{"two_askers_name_both", i18n.English, asked, noteRow("curl", on, phpini.EffectiveOn, phpini.EffectiveOn), "laravel/framework and guzzlehttp/guzzle ask for it."},
		{"two_askers_in_spanish", "es", asked, noteRow("curl", on, phpini.EffectiveOn, phpini.EffectiveOn), "La piden laravel/framework y guzzlehttp/guzzle."},
		{"one_asker_in_spanish_and_a_version_that_turns_it_off", "es", asked, noteRow("gd", on, phpini.EffectiveOff, phpini.EffectiveOn), "La pide phpoffice/phpspreadsheet. PHP 8.4 la tiene apagada."},
		{"nobody_asks_for_it", i18n.English, asked, noteRow("soap", inherit, phpini.EffectiveOff, phpini.EffectiveOff), "The project does not ask for it."},
		{"a_version_turns_on_what_the_global_layer_does_not", i18n.English, Project{Present: true}, noteRow("xdebug", inherit, phpini.EffectiveMissing, phpini.EffectiveOn), "The project does not ask for it. PHP 8.5 has it on. PHP 8.4 has no DLL of it."},
		{"every_version_that_differs_is_named_together", i18n.English, Project{}, noteRow("gd", on, phpini.EffectiveOff, phpini.EffectiveOff), "PHP 8.4 and 8.5 have it off."},
		{"every_version_that_differs_is_named_together_in_spanish", "es", Project{}, noteRow("gd", on, phpini.EffectiveOff, phpini.EffectiveOff), "PHP 8.4 y 8.5 la tienen apagada."},
		{"no_project_and_no_difference_says_the_global_layer_does_it", i18n.English, Project{}, noteRow("curl", on, phpini.EffectiveOn, phpini.EffectiveOn), "On in the global configuration."},
		{"no_project_and_no_layer_that_turns_it_on", i18n.English, Project{}, noteRow("soap", inherit, phpini.EffectiveOff, phpini.EffectiveOff), "No layer turns it on."},
		{"no_layer_turns_it_on_in_spanish", "es", Project{}, noteRow("soap", inherit, phpini.EffectiveOff, phpini.EffectiveOff), "Ninguna capa la enciende."},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := noteScreen(t, test.lang, test.project, test.row).Note(100)

			want := Note{Title: test.row.Name, Line: test.want}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("the note of %s (-want +got):\n%s", test.row.Name, diff)
			}
		})
	}
}

func TestNote_NamesAsManyAskersAsTheBoxHasRoomFor(t *testing.T) {
	t.Parallel()

	asked := Project{Present: true, Asked: map[string][]string{"gd": {"acme/images", "acme/reports", "acme/mailer"}}}
	got := noteScreen(t, i18n.English, asked, noteRow("gd", on, phpini.EffectiveOff, phpini.EffectiveOn))

	tests := []struct {
		name string
		room int
		want string
	}{
		{"all_of_them_when_they_fit", 73, "acme/images, acme/reports and acme/mailer ask for it. PHP 8.4 has it off."},
		{"the_first_ones_and_that_there_are_more", 72, "acme/images, acme/reports and more ask for it. PHP 8.4 has it off."},
		{"one_when_not_even_two_fit", 10, "acme/images and more ask for it. PHP 8.4 has it off."},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if line := got.Note(test.room).Line; line != test.want {
				t.Errorf("Note(%d) says %q, want %q", test.room, line, test.want)
			}
		})
	}
}

func TestNote_FollowsTheRowOfTheCursor(t *testing.T) {
	t.Parallel()

	got := play(t, noteScreen(t, i18n.English, Project{}, noteRow("curl", on, phpini.EffectiveOn, phpini.EffectiveOn), noteRow("soap", inherit, phpini.EffectiveOff, phpini.EffectiveOff)), "down")

	want := Note{Title: "soap", Line: "No layer turns it on."}
	if diff := cmp.Diff(want, got.Note(100)); diff != "" {
		t.Errorf("the note after down (-want +got):\n%s", diff)
	}
}

func TestNote_DescribesTheSavedLayersAndNotTheChangesThatWait(t *testing.T) {
	t.Parallel()

	got := play(t, noteScreen(t, i18n.English, Project{}, noteRow("curl", on, phpini.EffectiveOn, phpini.EffectiveOn)), "space")

	if got.Pending() != 1 {
		t.Fatalf("there are %d changes waiting, want the one that space made", got.Pending())
	}

	if line := got.Note(100).Line; line != "On in the global configuration." {
		t.Errorf("the note with curl waiting to go off is %q, want what the saved layers say", line)
	}
}

func TestNote_IsEmptyWhereThereIsNoRowToSpeakOf(t *testing.T) {
	t.Parallel()

	empty := New(t.Context(), english(t))
	loaded := noteScreen(t, i18n.English, Project{})

	tests := []struct {
		name  string
		model Model
	}{
		{"before_the_layers_are_read", empty},
		{"without_a_row", loaded},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := test.model.Note(100); got != (Note{}) {
				t.Errorf("Note(100) = %+v, want none", got)
			}
		})
	}
}

func TestNote_ASettingSaysWhatItDoesOrWhereItsValueComesFrom(t *testing.T) {
	t.Parallel()

	both := map[string]*string{"8.4": nil, "8.5": nil}
	settings := phpini.SettingMatrix{
		Versions:         []string{"8.4", "8.5"},
		EffectiveVersion: new("8.5"),
		Settings: []phpini.SettingRow{
			{Directive: "date.timezone", Global: new("America/Lima"), Layers: both, Effective: new("America/Lima"), Known: true},
			{Directive: "max_execution_time", Layers: map[string]*string{"8.4": nil, "8.5": new("120")}, Effective: new("120"), Known: true},
			{Directive: "memory_limit", Global: new("-1"), Layers: map[string]*string{"8.4": nil, "8.5": new("512M")}, Effective: new("512M"), Known: true},
			{Directive: "pcov.enabled", Layers: map[string]*string{"8.4": new("1"), "8.5": nil}},
			{Directive: "upload_max_filesize", Layers: map[string]*string{"8.4": new("2M"), "8.5": new("4M")}, Effective: new("4M")},
		},
	}

	tests := []struct {
		name string
		lang i18n.Lang
		down int
		want Note
	}{
		{"a_directive_that_the_first_global_layer_sets_says_what_it_does", i18n.English, 2, Note{"memory_limit", "Most memory that a script can take. -1 is no limit."}},
		{"the_same_in_spanish", "es", 2, Note{"memory_limit", "Memoria máxima de un script. -1 es sin límite."}},
		{"the_global_layer_gives_the_value", i18n.English, 0, Note{"date.timezone", "The global configuration sets it."}},
		{"the_layer_of_the_effective_version_gives_the_value", i18n.English, 1, Note{"max_execution_time", "PHP 8.5 sets it."}},
		{"the_layer_of_the_effective_version_in_spanish", "es", 1, Note{"max_execution_time", "PHP 8.5 la define."}},
		{"a_version_that_is_not_the_effective_one_gives_it", i18n.English, 3, Note{"pcov.enabled", "PHP 8.4 sets it."}},
		{"the_effective_version_comes_first_when_the_others_set_it_too", i18n.English, 4, Note{"upload_max_filesize", "PHP 8.5 sets it."}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := settingsScreen(t, Options{Translator: translator(t, test.lang)}, settings, 100, 20).Show(Settings)
			keys := make([]string, test.down)

			for i := range keys {
				keys[i] = "down"
			}

			if diff := cmp.Diff(test.want, play(t, got, keys...).Note(100)); diff != "" {
				t.Errorf("the note after %d downs (-want +got):\n%s", test.down, diff)
			}
		})
	}
}

func TestNote_ADirectiveThatNoLayerSetsSaysSo(t *testing.T) {
	t.Parallel()

	settings := phpini.SettingMatrix{
		Versions:         []string{"8.4", "8.5"},
		EffectiveVersion: new("8.5"),
		Settings: []phpini.SettingRow{
			{Directive: "upload_max_filesize", Layers: map[string]*string{"8.4": nil, "8.5": nil}, Effective: new("2M"), Known: true},
		},
	}

	got := play(t, settingsScreen(t, english(t), settings, 100, 20).Show(Settings), "/", "u", "p", "l", "enter")

	want := Note{Title: "upload_max_filesize", Line: "No layer sets it."}
	if diff := cmp.Diff(want, got.Note(100)); diff != "" {
		t.Errorf("the note of a directive that the search added (-want +got):\n%s", diff)
	}
}

func TestNote_WithNoActiveVersionEveryVersionThatSetsAValueIsNamed(t *testing.T) {
	t.Parallel()

	settings := phpini.SettingMatrix{
		Versions: []string{"8.4", "8.5"},
		Settings: []phpini.SettingRow{
			{Directive: "upload_max_filesize", Layers: map[string]*string{"8.4": new("2M"), "8.5": new("4M")}},
		},
	}

	tests := []struct {
		name string
		lang i18n.Lang
		want string
	}{
		{"in_english", i18n.English, "PHP 8.4 and 8.5 set it."},
		{"in_spanish", "es", "PHP 8.4 y 8.5 la definen."},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := settingsScreen(t, Options{Translator: translator(t, test.lang)}, settings, 100, 20).Show(Settings)

			if line := got.Note(100).Line; line != test.want {
				t.Errorf("the note is %q, want %q", line, test.want)
			}
		})
	}
}
