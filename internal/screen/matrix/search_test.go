package matrix

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
)

// rowNames returns the names of the extensions that frame draws a row for,
// in the order of the rows.
func rowNames(frame string) []string {
	var names []string

	for line := range strings.SplitSeq(frame, "\n") {
		words := wordsOf(line)
		if len(words) == 0 {
			continue
		}

		switch words[0] {
		case "curl", "gd", "pcov", "xdebug":
			names = append(names, words[0])
		}
	}

	return names
}

// searchLine returns the line of frame that shows the filter, and an empty
// text when it shows none.
func searchLine(frame string) string {
	for line := range strings.SplitSeq(frame, "\n") {
		if text := strings.TrimSpace(line); strings.HasPrefix(text, "/") {
			return text
		}
	}

	return ""
}

func TestSearch_FiltersTheRowsAsTheUserTypes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		keys     []string
		wantRows []string
		wantLine string
	}{
		{"nothing_typed_shows_every_row", nil, []string{"curl", "gd", "pcov", "xdebug"}, ""},
		{"the_slash_opens_the_search", []string{"/"}, []string{"curl", "gd", "pcov", "xdebug"}, "/ _"},
		{"a_letter_filters_at_once", []string{"/", "g"}, []string{"gd", "xdebug"}, "/ g_"},
		{"it_ignores_case", []string{"/", "G", "D"}, []string{"gd"}, "/ GD_"},
		{"more_letters_narrow_it", []string{"/", "g", "d"}, []string{"gd"}, "/ gd_"},
		{"a_name_that_holds_the_text_matches_in_any_place", []string{"/", "e", "b"}, []string{"xdebug"}, "/ eb_"},
		{"backspace_widens_it", []string{"/", "g", "d", "backspace", "backspace"}, []string{"curl", "gd", "pcov", "xdebug"}, "/ _"},
		{"no_name_matches", []string{"/", "z"}, nil, "/ z_"},
		{"enter_keeps_the_filter", []string{"/", "g", "enter"}, []string{"gd", "xdebug"}, "/ g"},
		{"esc_clears_it_while_typing", []string{"/", "g", "esc"}, []string{"curl", "gd", "pcov", "xdebug"}, ""},
		{"esc_clears_a_kept_filter", []string{"/", "g", "enter", "esc"}, []string{"curl", "gd", "pcov", "xdebug"}, ""},
		{"a_second_slash_reopens_a_kept_filter", []string{"/", "g", "enter", "/", "d"}, []string{"gd"}, "/ gd_"},
		{"q_is_a_letter_while_typing", []string{"/", "q"}, nil, "/ q_"},
		{"space_is_a_character_while_typing", []string{"/", "x", "space"}, nil, "/ x _"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := play(t, screenOf(t, english(t), twoVersions(), 80, 12), test.keys...)

			frame := got.View().Content
			if diff := cmp.Diff(test.wantRows, rowNames(frame)); diff != "" {
				t.Errorf("the rows after %v (-want +got):\n%s", test.keys, diff)
			}

			if line := searchLine(frame); line != test.wantLine {
				t.Errorf("the line of the filter after %v is %q, want %q", test.keys, line, test.wantLine)
			}
		})
	}
}

func TestSearch_KeepsTheCursorOnTheRowItFilters(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		keys        []string
		wantRow     int
		wantPending string
	}{
		{"the_cursor_goes_back_to_the_first_row", []string{"down", "down", "down", "/", "g"}, 0, ""},
		{"space_changes_the_cell_of_the_filtered_row", []string{"/", "x", "enter", "space"}, 0, "xdebug"},
		{"a_cursor_that_moved_down_in_the_filter_changes_that_row", []string{"/", "g", "enter", "down", "space"}, 1, "xdebug"},
		{"up_and_down_move_while_typing", []string{"/", "g", "down"}, 1, ""},
		{"with_no_match_there_is_nothing_to_change", []string{"/", "z", "enter", "space"}, 0, ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := play(t, screenOf(t, english(t), twoVersions(), 80, 12), test.keys...)
			if got.position().row != test.wantRow {
				t.Errorf("after %v the cursor is on row %d, want %d", test.keys, got.position().row, test.wantRow)
			}

			var names []string

			for key := range got.pending {
				names = append(names, key.name)
			}

			if test.wantPending == "" && len(names) != 0 || test.wantPending != "" && !cmp.Equal(names, []string{test.wantPending}) {
				t.Errorf("after %v the pending changes are of %v, want %q", test.keys, names, test.wantPending)
			}
		})
	}
}

func TestSearch_TheCaretIsAlwaysInSight(t *testing.T) {
	t.Parallel()

	got := play(t, screenOf(t, english(t), twoVersions(), 30, 12), append([]string{"/"}, typing("abcdefghijklmnopqrstuvwxyz0123456789")...)...)

	if line := got.tail()[0]; line != "  / …opqrstuvwxyz0123456789_" {
		t.Errorf("the filter of a long text is %q, want its end with the caret", line)
	}

	if line := play(t, got, "enter").tail()[0]; line != "  / abcdefghijklmnopqrstuvw…" {
		t.Errorf("the long filter that is kept is %q, want its start", line)
	}
}

func TestSearch_TellsTheScreenWhileItTakesTheKeys(t *testing.T) {
	t.Parallel()

	got := play(t, screenOf(t, english(t), twoVersions(), 80, 12), "/")
	if !got.Typing() {
		t.Error("after the slash the matrix does not say that it takes the keys as text")
	}

	if got = play(t, got, "g", "enter"); got.Typing() {
		t.Error("after enter the matrix still says that it takes the keys as text")
	}
}

func TestSearch_EscDropsPendingChangesOnlyOnceTheSearchIsClosed(t *testing.T) {
	t.Parallel()

	m := screenOf(t, english(t), twoVersions(), 80, 12)

	got := play(t, m, "space", "/", "g", "enter")
	if len(got.pending) != 1 {
		t.Fatalf("keeping the filter left %d pending changes, want 1", len(got.pending))
	}

	got = play(t, got, "esc")
	if len(got.pending) != 1 || got.position().search.text() != "" {
		t.Errorf("the first esc left %d pending changes and the filter %q, want 1 and none", len(got.pending), got.position().search.text())
	}

	got = play(t, got, "esc")
	if len(got.pending) != 0 {
		t.Errorf("the second esc left %d pending changes, want none", len(got.pending))
	}
}

func TestSearch_BelongsToItsTab(t *testing.T) {
	t.Parallel()

	got := play(t, screenOf(t, Options{Translator: translator(t, i18n.English)}, twoVersions(), 80, 12), "/", "g", "enter").Show(Settings)
	if line := searchLine(got.View().Content); line != "" {
		t.Errorf("the filter line on Settings is %q, want none", line)
	}

	got = got.Show(Extensions)
	if line := searchLine(got.View().Content); line != "/ g" {
		t.Errorf("the filter line back on Extensions is %q, want the kept filter", line)
	}
}
