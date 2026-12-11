package screen

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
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

	got, _ := play(t, onSettings(t), onMemoryLimit("enter")...)
	if !got.edit.open {
		t.Fatal("enter did not open the input")
	}

	if diff := cmp.Diff([]string{"512M_", "·", "·", "512M"}, cellsOf(got.View().Content, "memory_limit")); diff != "" {
		t.Errorf("the cells of memory_limit with the input open (-want +got):\n%s", diff)
	}

	if !strings.Contains(got.View().Content, "enter: keep   esc: drop") {
		t.Errorf("the footer does not say what enter and esc do while editing:\n%s", got.View().Content)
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

			got, _ := play(t, onSettings(t), onMemoryLimit(append([]string{"enter"}, test.keys...)...)...)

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

	got, _ := play(t, onSettings(t), onMemoryLimit("enter", "1", "G", "esc")...)

	if got.edit.open || len(got.pending) != 0 {
		t.Errorf("after esc the input is open = %v and %d changes are pending, want neither", got.edit.open, len(got.pending))
	}

	if diff := cmp.Diff([]string{"512M", "·", "·", "512M"}, cellsOf(got.View().Content, "memory_limit")); diff != "" {
		t.Errorf("the cells of memory_limit after esc (-want +got):\n%s", diff)
	}
}

func TestEdit_EveryKeyGoesToTheInputWhileItIsOpen(t *testing.T) {
	t.Parallel()

	got, quit := play(t, onSettings(t), onMemoryLimit("enter", "q", "tab", "?", "/")...)

	if quit || got.tab != tabSettings || got.showHelp || got.position().search.typing {
		t.Errorf("keys typed into the input quit = %v, changed the tab to %v, opened the help = %v or the search = %v", quit, got.tab, got.showHelp, got.position().search.typing)
	}

	if diff := cmp.Diff([]string{"512Mq?/_", "·", "·", "512M"}, cellsOf(got.View().Content, "memory_limit")); diff != "" {
		t.Errorf("the cells while typing (-want +got):\n%s", diff)
	}

	if _, quit := play(t, got, "ctrl+c"); !quit {
		t.Error("ctrl+c did not quit while the input was open")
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

			got, _ := play(t, onSettings(t), test.keys...)

			if !got.edit.open || len(got.pending) != 0 {
				t.Errorf("after a refused value the input is open = %v and %d changes are pending, want it open and none", got.edit.open, len(got.pending))
			}

			if frame := got.View().Content; !strings.Contains(frame, test.wantStatus) {
				t.Errorf("the footer after %v lacks %q:\n%s", test.keys, test.wantStatus, frame)
			}

			if got, _ = play(t, got, "backspace"); strings.Contains(got.View().Content, test.wantStatus) {
				t.Errorf("the reason of the refusal stays after the next key:\n%s", got.View().Content)
			}
		})
	}
}

func TestEdit_ARefusedValueCanBeFixedAndKept(t *testing.T) {
	t.Parallel()

	got, _ := play(t, onSettings(t), onMemoryLimit("enter", "\"", "enter", "backspace", "1", "enter")...)

	if got.edit.open || len(got.pending) != 1 {
		t.Errorf("after the fix the input is open = %v and %d changes are pending, want it closed and 1", got.edit.open, len(got.pending))
	}

	if diff := cmp.Diff([]string{"512M1*", "·", "·", "512M"}, cellsOf(got.View().Content, "memory_limit")); diff != "" {
		t.Errorf("the cells of memory_limit (-want +got):\n%s", diff)
	}
}

func TestEdit_APastedLineBreakIsRefused(t *testing.T) {
	t.Parallel()

	got, _ := play(t, onSettings(t), onMemoryLimit("enter")...)

	next, _ := got.Update(tea.PasteMsg{Content: "a\nb"})
	got = asModel(t, next)

	if frame := got.View().Content; !strings.Contains(frame, "A value cannot hold a line break") || !got.edit.open {
		t.Errorf("a pasted line break left the input open = %v, and the frame without the reason:\n%s", got.edit.open, frame)
	}

	next, _ = got.Update(tea.PasteMsg{Content: "7"})
	got = asModel(t, next)

	if diff := cmp.Diff([]string{"512M7_", "·", "·", "512M"}, cellsOf(got.View().Content, "memory_limit")); diff != "" {
		t.Errorf("the cells of memory_limit after a pasted 7 (-want +got):\n%s", diff)
	}
}

func TestEdit_APastedTextGoesToTheSearchWhileItIsTyped(t *testing.T) {
	t.Parallel()

	got, _ := play(t, onSettings(t), "/")

	next, _ := got.Update(tea.PasteMsg{Content: "mem"})

	got = asModel(t, next)
	if diff := cmp.Diff([]string{"memory_limit"}, directivesOf(got.View().Content)); diff != "" {
		t.Errorf("the rows after a pasted search (-want +got):\n%s", diff)
	}

	if text := got.position().search.text(); text != "mem" {
		t.Errorf("the search holds %q, want mem", text)
	}

	next, _ = asModel(t, onSettings(t)).Update(tea.PasteMsg{Content: "mem"})
	if got = asModel(t, next); got.position().search.text() != "" || got.edit.open {
		t.Error("a paste with no input open changed the screen")
	}
}

func TestEdit_AValueNoPHPKnowsIsKeptWithANotice(t *testing.T) {
	t.Parallel()

	// pcov.enabled is the last of the three rows of the tab.
	got, _ := play(t, onSettings(t), "down", "down", "right", "right", "enter", "1", "enter")
	if len(got.pending) != 1 || got.edit.open {
		t.Errorf("the value was not kept: %d pending changes, input open = %v", len(got.pending), got.edit.open)
	}

	if frame := got.View().Content; !strings.Contains(frame, "No installed PHP knows pcov.enabled") {
		t.Errorf("the footer lacks the notice of an unknown directive:\n%s", frame)
	}

	known, _ := play(t, onSettings(t), onMemoryLimit("enter", "1", "enter")...)
	if strings.Contains(known.View().Content, "No installed PHP knows") {
		t.Errorf("the footer has the notice for a directive that PHP knows:\n%s", known.View().Content)
	}
}

func TestEdit_WithNoVersionInstalledNothingIsUnknown(t *testing.T) {
	t.Parallel()

	settings := settingsOf()
	settings.Versions = nil
	settings.EffectiveVersion = nil

	got, _ := play(t, settingsScreen(t, english(t), settings, 100, 14), "tab", "down", "down", "enter", "1", "enter")
	if len(got.pending) != 1 || strings.Contains(got.View().Content, "No installed PHP knows") {
		t.Errorf("with no version: %d pending changes and a notice in the frame:\n%s", len(got.pending), got.View().Content)
	}
}

func TestEdit_ThereIsNothingToEditWithNoRow(t *testing.T) {
	t.Parallel()

	got, _ := play(t, onSettings(t), "/", "z", "z", "enter", "enter", "x")
	if got.edit.open || len(got.pending) != 0 {
		t.Errorf("enter with no row opened the input = %v and made %d changes", got.edit.open, len(got.pending))
	}
}

func TestEdit_TellsItsRefusalsInSpanish(t *testing.T) {
	t.Parallel()

	opts := Options{Translator: translator(t, i18n.Lang("es"))}
	got, _ := play(t, settingsScreen(t, opts, settingsOf(), 100, 14), "tab", "down", "enter", "\"", "enter")

	if frame := got.View().Content; !strings.Contains(frame, "Un valor no puede tener comillas dobles") {
		t.Errorf("the Spanish footer lacks the reason:\n%s", frame)
	}
}

func TestEdit_PaintsItsRefusalRedWithColor(t *testing.T) {
	t.Parallel()

	got, _ := play(t, settingsScreen(t, withColor(t), settingsOf(), 100, 14), "tab", "down", "enter", "\"", "enter")
	if frame := got.View().Content; !strings.Contains(frame, "\x1b[31mA value cannot hold a double quote") {
		t.Errorf("the reason of the refusal is not red:\n%q", frame)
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

	got, _ := play(t, onSettings(t), "delete", "down", "delete", "enter", "esc")
	if got.edit.open || len(got.pending) != 1 {
		t.Errorf("after esc on an edit the input is open = %v and %d changes are pending, want it closed and 1", got.edit.open, len(got.pending))
	}

	if got, _ = play(t, got, "esc"); len(got.pending) != 0 {
		t.Errorf("a second esc left %d pending changes, want none", len(got.pending))
	}
}

func TestEdit_EnterAndDeleteDoNothingWhileTheListOfKeysIsOpen(t *testing.T) {
	t.Parallel()

	got, _ := play(t, onSettings(t), "down", "?", "enter", "delete")
	if got.edit.open || len(got.pending) != 0 || !got.showHelp {
		t.Errorf("on the open list enter and delete opened an edit = %v and made %d changes; help = %v", got.edit.open, len(got.pending), got.showHelp)
	}
}
