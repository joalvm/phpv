package matrix

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// onMemoryLimit returns the keys that move the cursor of the Settings tab
// to the global cell of memory_limit, whose value is 512M, followed by
// keys.
func onMemoryLimit(keys ...string) []string {
	return append([]string{"down"}, keys...)
}

// typing returns the keys that type text, one key for each character.
func typing(text string) []string {
	keys := make([]string, 0, len(text))
	for _, r := range text {
		keys = append(keys, string(r))
	}

	return keys
}

func TestEdit_EnterOpensAnInputOverTheCellWithItsValue(t *testing.T) {
	t.Parallel()

	got := play(t, onSettings(t), onMemoryLimit("enter")...)
	if !got.edit.open {
		t.Fatal("enter did not open the input")
	}

	if diff := cmp.Diff([]string{"512M_", "·", "·", "512M"}, cellsOf(got.View().Content, "memory_limit")); diff != "" {
		t.Errorf("the cells of memory_limit with the input open (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]Hint{{"enter", "keep"}, {"esc", "drop"}}, got.Hints()); diff != "" {
		t.Errorf("the hints while editing (-want +got):\n%s", diff)
	}
}

func TestEdit_AnEditedValueIsKeptAsAPendingChange(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		keys []string
		want []string
	}{
		{"a_new_value", []string{"backspace", "backspace", "backspace", "backspace", "1", "G", "enter"}, []string{"1G*", "·", "·", "512M"}},
		{"text_added_at_the_end", []string{"0", "enter"}, []string{"512M0*", "·", "·", "512M"}},
		{"the_caret_moves", []string{"left", "left", "9", "enter"}, []string{"5192M*", "·", "·", "512M"}},
		{"an_empty_value", []string{"backspace", "backspace", "backspace", "backspace", "enter"}, []string{`""*`, "·", "·", "512M"}},
		{"a_value_edited_back_is_no_change", []string{"1", "backspace", "enter"}, []string{"512M", "·", "·", "512M"}},
		{"a_cell_that_inherits_gets_a_value", []string{"esc", "right", "enter", "2", "5", "6", "M", "enter"}, []string{"512M", "256M*", "·", "512M"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := play(t, onSettings(t), onMemoryLimit(append([]string{"enter"}, test.keys...)...)...)

			if got.edit.open {
				t.Errorf("the input is still open after %v", test.keys)
			}

			if diff := cmp.Diff(test.want, cellsOf(got.View().Content, "memory_limit")); diff != "" {
				t.Errorf("the cells of memory_limit after %v (-want +got):\n%s", test.keys, diff)
			}
		})
	}
}

func TestEdit_EscDropsTheEdit(t *testing.T) {
	t.Parallel()

	got := play(t, onSettings(t), onMemoryLimit("enter", "1", "G", "esc")...)

	if got.edit.open || len(got.pending) != 0 {
		t.Errorf("after esc the input is open = %v and %d changes are pending, want neither", got.edit.open, len(got.pending))
	}

	if diff := cmp.Diff([]string{"512M", "·", "·", "512M"}, cellsOf(got.View().Content, "memory_limit")); diff != "" {
		t.Errorf("the cells of memory_limit after esc (-want +got):\n%s", diff)
	}
}

func TestEdit_EveryKeyGoesToTheInputWhileItIsOpen(t *testing.T) {
	t.Parallel()

	got := play(t, onSettings(t), onMemoryLimit("enter", "q", "tab", "?", "/")...)

	if !got.Typing() || got.face != Settings || got.position().search.typing {
		t.Errorf("keys typed into the input: typing = %v, tab = %v, search = %v; want the input open on Settings and no search", got.Typing(), got.face, got.position().search.typing)
	}

	if diff := cmp.Diff([]string{"512Mq?/_", "·", "·", "512M"}, cellsOf(got.View().Content, "memory_limit")); diff != "" {
		t.Errorf("the cells while typing (-want +got):\n%s", diff)
	}
}

func TestEdit_RefusesWhatNoLayerCanHold(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		keys       []string
		wantStatus string
	}{
		{"a_double_quote", onMemoryLimit("enter", "\"", "enter"), "A value cannot hold a double quote"},
		{"a_double_quote_among_text", onMemoryLimit(append(append([]string{"enter"}, typing("a\"b")...), "enter")...), "A value cannot hold a double quote"},
		{"extension_dir", []string{"/", "e", "x", "t", "enter", "enter", "x", "enter"}, "phpv sets extension_dir itself"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, notes := playNotes(t, onSettings(t), test.keys...)

			if !got.edit.open || len(got.pending) != 0 {
				t.Errorf("after a refused value the input is open = %v and %d changes are pending, want it open and none", got.edit.open, len(got.pending))
			}

			if printed := said(t, i18n.English, notes); !strings.Contains(printed, test.wantStatus) {
				t.Errorf("the notice after %v lacks %q:\n%s", test.keys, test.wantStatus, printed)
			}

			if _, notes = playNotes(t, got, "backspace"); len(notes) != 0 {
				t.Errorf("the next key sent %d more notices, want none", len(notes))
			}
		})
	}
}

func TestEdit_ARefusedValueCanBeFixedAndKept(t *testing.T) {
	t.Parallel()

	got := play(t, onSettings(t), onMemoryLimit("enter", "\"", "enter", "backspace", "1", "enter")...)

	if got.edit.open || len(got.pending) != 1 {
		t.Errorf("after the fix the input is open = %v and %d changes are pending, want it closed and 1", got.edit.open, len(got.pending))
	}

	if diff := cmp.Diff([]string{"512M1*", "·", "·", "512M"}, cellsOf(got.View().Content, "memory_limit")); diff != "" {
		t.Errorf("the cells of memory_limit (-want +got):\n%s", diff)
	}
}

func TestEdit_APastedLineBreakIsRefused(t *testing.T) {
	t.Parallel()

	got := play(t, onSettings(t), onMemoryLimit("enter")...)

	got, cmd := got.Update(tea.PasteMsg{Content: "a\nb"})

	if printed := said(t, i18n.English, noticesOf(cmd)); !strings.Contains(printed, "A value cannot hold a line break") || !got.edit.open {
		t.Errorf("a pasted line break left the input open = %v, and the notice is %q", got.edit.open, printed)
	}

	got, _ = got.Update(tea.PasteMsg{Content: "7"})

	if diff := cmp.Diff([]string{"512M7_", "·", "·", "512M"}, cellsOf(got.View().Content, "memory_limit")); diff != "" {
		t.Errorf("the cells of memory_limit after a pasted 7 (-want +got):\n%s", diff)
	}
}

func TestEdit_APastedTextGoesToTheSearchWhileItIsTyped(t *testing.T) {
	t.Parallel()

	got := play(t, onSettings(t), "/")

	next, _ := got.Update(tea.PasteMsg{Content: "mem"})

	got = next
	if diff := cmp.Diff([]string{"memory_limit"}, directivesOf(got.View().Content)); diff != "" {
		t.Errorf("the rows after a pasted search (-want +got):\n%s", diff)
	}

	if text := got.position().search.text(); text != "mem" {
		t.Errorf("the search holds %q, want mem", text)
	}

	next, _ = onSettings(t).Update(tea.PasteMsg{Content: "mem"})
	if got = next; got.position().search.text() != "" || got.edit.open {
		t.Error("a paste with no input open changed the screen")
	}
}

func TestEdit_AValueNoPHPKnowsIsKeptWithANotice(t *testing.T) {
	t.Parallel()

	// pcov.enabled is the last of the three rows of the tab.
	got, notes := playNotes(t, onSettings(t), "down", "down", "right", "right", "enter", "1", "enter")
	if len(got.pending) != 1 || got.edit.open {
		t.Errorf("the value was not kept: %d pending changes, input open = %v", len(got.pending), got.edit.open)
	}

	if len(notes) != 1 || notes[0].Kind != Warning {
		t.Fatalf("the notices of a value that no PHP knows = %+v, want one warning", notes)
	}

	if printed := said(t, i18n.English, notes); !strings.Contains(printed, "No installed PHP knows pcov.enabled") {
		t.Errorf("the notice lacks the words of an unknown directive: %q", printed)
	}

	if _, known := playNotes(t, onSettings(t), onMemoryLimit("enter", "1", "enter")...); len(known) != 0 {
		t.Errorf("a directive that PHP knows sent the notices %+v, want none", known)
	}
}

func TestEdit_WithNoVersionInstalledNothingIsUnknown(t *testing.T) {
	t.Parallel()

	settings := settingsOf()
	settings.Versions = nil
	settings.EffectiveVersion = nil

	got, notes := playNotes(t, settingsScreen(t, english(t), settings, 100, 14).Show(Settings), "down", "down", "enter", "1", "enter")
	if len(got.pending) != 1 || len(notes) != 0 {
		t.Errorf("with no version: %d pending changes and the notices %+v, want 1 and none", len(got.pending), notes)
	}
}

func TestEdit_ThereIsNothingToEditWithNoRow(t *testing.T) {
	t.Parallel()

	got := play(t, onSettings(t), "/", "z", "z", "enter", "enter", "x")
	if got.edit.open || len(got.pending) != 0 {
		t.Errorf("enter with no row opened the input = %v and made %d changes", got.edit.open, len(got.pending))
	}
}

func TestEdit_TellsItsRefusalsInSpanish(t *testing.T) {
	t.Parallel()

	opts := Options{Translator: translator(t, i18n.Lang("es"))}
	_, notes := playNotes(t, settingsScreen(t, opts, settingsOf(), 100, 14).Show(Settings), "down", "enter", "\"", "enter")

	if printed := said(t, "es", notes); !strings.Contains(printed, "Un valor no puede tener comillas dobles") {
		t.Errorf("the Spanish notice lacks the reason: %q", printed)
	}
}

func TestRefusal_NamesTheRuleThatAValueBreaks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		directive string
		value     string
		want      string
	}{
		{"a_plain_value", "memory_limit", "512M", ""},
		{"the_empty_value", "memory_limit", "", ""},
		{"a_line_feed", "memory_limit", "a\nb", "screen.edit_line_break"},
		{"a_carriage_return", "memory_limit", "a\rb", "screen.edit_line_break"},
		{"a_double_quote", "memory_limit", `a"b`, "screen.edit_double_quote"},
		{"extension_dir_with_any_value", "extension_dir", "ext", "screen.edit_extension_dir"},
		{"extension_dir_comes_first", "extension_dir", "a\nb", "screen.edit_extension_dir"},
		{"a_line_break_comes_before_a_quote", "memory_limit", "\"\n", "screen.edit_line_break"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := refusal(test.directive, test.value); got != test.want {
				t.Errorf("refusal(%q, %q) = %q, want %q", test.directive, test.value, got, test.want)
			}
		})
	}
}

func TestEdit_EscClosesTheEditAndKeepsWhatIsPending(t *testing.T) {
	t.Parallel()

	got := play(t, onSettings(t), "delete", "down", "delete", "enter", "esc")
	if got.edit.open || len(got.pending) != 1 {
		t.Errorf("after esc on an edit the input is open = %v and %d changes are pending, want it closed and 1", got.edit.open, len(got.pending))
	}

	if got = play(t, got, "esc"); len(got.pending) != 0 {
		t.Errorf("a second esc left %d pending changes, want none", len(got.pending))
	}
}

// TestEdit_TheCaretIsAlwaysInSight types in a cell of a value that is longer than
// its line: the line shows the part around the caret, and no column moves.
func TestEdit_TheCaretIsAlwaysInSight(t *testing.T) {
	t.Parallel()

	settings := phpini.SettingMatrix{
		Versions: []string{"8.5"},
		Settings: []phpini.SettingRow{
			{Directive: "error_log", Global: new("C:/logs/"), Layers: map[string]*string{"8.5": new("on")}, Known: true},
		},
	}
	open := play(t, settingsScreen(t, english(t), settings, 60, 14).Show(Settings), "enter")

	tests := []struct {
		name string
		keys []string
		want string
	}{
		{"a_text_that_fits_leaves_the_other_cells", nil, "  › error_log           C:/logs/_   on"},
		{"a_longer_one_goes_over_them", typing("a/b/c"), "  › error_log           C:/logs/a/b/c_"},
		{"one_longer_than_the_line_shows_its_end", typing("abcdefghijklmnopqrstuvwxyz0123456789"), "  › error_log           …efghijklmnopqrstuvwxyz0123456789_"},
		{"and_its_start_at_home", append(typing("abcdefghijklmnopqrstuvwxyz0123456789"), "home"), "  › error_log           _C:/logs/abcdefghijklmnopqrstuvwx…"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			lines := strings.Split(play(t, open, test.keys...).View().Content, "\n")
			if diff := cmp.Diff(test.want, lines[1]); diff != "" {
				t.Errorf("the row under edit (-want +got):\n%s", diff)
			}
		})
	}
}
