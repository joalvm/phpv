package screen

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
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}

		switch fields[0] {
		case "curl", "gd", "pcov", "xdebug":
			names = append(names, fields[0])
		}
	}

	return names
}

// tabsLine returns the line of the tabs of frame.
func tabsLine(frame string) string {
	for line := range strings.SplitSeq(frame, "\n") {
		if strings.Contains(line, "Extensions") || strings.Contains(line, "Extensiones") {
			return line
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
		wantTabs string
	}{
		{"nothing_typed_shows_every_row", nil, []string{"curl", "gd", "pcov", "xdebug"}, "/ search"},
		{"the_slash_opens_the_search", []string{"/"}, []string{"curl", "gd", "pcov", "xdebug"}, "/ _"},
		{"a_letter_filters_at_once", []string{"/", "g"}, []string{"gd", "xdebug"}, "/ g_"},
		{"it_ignores_case", []string{"/", "G", "D"}, []string{"gd"}, "/ GD_"},
		{"more_letters_narrow_it", []string{"/", "g", "d"}, []string{"gd"}, "/ gd_"},
		{"a_name_that_holds_the_text_matches_in_any_place", []string{"/", "e", "b"}, []string{"xdebug"}, "/ eb_"},
		{"backspace_widens_it", []string{"/", "g", "d", "backspace", "backspace"}, []string{"curl", "gd", "pcov", "xdebug"}, "/ _"},
		{"no_name_matches", []string{"/", "z"}, nil, "/ z_"},
		{"enter_keeps_the_filter", []string{"/", "g", "enter"}, []string{"gd", "xdebug"}, "/ g"},
		{"esc_clears_it_while_typing", []string{"/", "g", "esc"}, []string{"curl", "gd", "pcov", "xdebug"}, "/ search"},
		{"esc_clears_a_kept_filter", []string{"/", "g", "enter", "esc"}, []string{"curl", "gd", "pcov", "xdebug"}, "/ search"},
		{"a_second_slash_reopens_a_kept_filter", []string{"/", "g", "enter", "/", "d"}, []string{"gd"}, "/ gd_"},
		{"q_is_a_letter_while_typing", []string{"/", "q"}, nil, "/ q_"},
		{"space_is_a_character_while_typing", []string{"/", "x", "space"}, nil, "/ x _"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, quit := play(t, screenOf(t, english(t), twoVersions(), 80, 12), test.keys...)
			if quit {
				t.Fatalf("%v quit the screen", test.keys)
			}

			frame := got.View().Content
			if diff := cmp.Diff(test.wantRows, rowNames(frame)); diff != "" {
				t.Errorf("the rows after %v (-want +got):\n%s", test.keys, diff)
			}

			if line := tabsLine(frame); !strings.HasSuffix(line, test.wantTabs) {
				t.Errorf("the tabs line after %v is %q, want it to end with %q", test.keys, line, test.wantTabs)
			}
		})
	}
}

func TestSearch_SaysItsHintInTheLanguageOfTheUser(t *testing.T) {
	t.Parallel()

	got, _ := play(t, screenOf(t, Options{Translator: translator(t, "es")}, twoVersions(), 80, 12))
	if line := tabsLine(got.View().Content); !strings.HasSuffix(line, "/ buscar") {
		t.Errorf("the tabs line is %q, want it to end with the Spanish hint", line)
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

			got, _ := play(t, screenOf(t, english(t), twoVersions(), 80, 12), test.keys...)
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

func TestSearch_QuitsOnlyWithCtrlCWhileTyping(t *testing.T) {
	t.Parallel()

	if _, quit := play(t, screenOf(t, english(t), twoVersions(), 80, 12), "/", "ctrl+c"); !quit {
		t.Error("ctrl+c while typing did not quit")
	}

	if _, quit := play(t, screenOf(t, english(t), twoVersions(), 80, 12), "/", "enter", "q"); !quit {
		t.Error("q after the search was kept did not quit")
	}
}

func TestSearch_EscDropsPendingChangesOnlyOnceTheSearchIsClosed(t *testing.T) {
	t.Parallel()

	m := screenOf(t, english(t), twoVersions(), 80, 12)

	got, _ := play(t, m, "space", "/", "g", "enter")
	if len(got.pending) != 1 {
		t.Fatalf("keeping the filter left %d pending changes, want 1", len(got.pending))
	}

	got, _ = play(t, got, "esc")
	if len(got.pending) != 1 || got.position().search.text() != "" {
		t.Errorf("the first esc left %d pending changes and the filter %q, want 1 and none", len(got.pending), got.position().search.text())
	}

	got, _ = play(t, got, "esc")
	if len(got.pending) != 0 {
		t.Errorf("the second esc left %d pending changes, want none", len(got.pending))
	}
}

func TestSearch_BelongsToItsTab(t *testing.T) {
	t.Parallel()

	got, _ := play(t, screenOf(t, Options{Translator: translator(t, i18n.English)}, twoVersions(), 80, 12), "/", "g", "enter", "tab")
	if line := tabsLine(got.View().Content); !strings.HasSuffix(line, "/ search") {
		t.Errorf("the tabs line on Settings is %q, want the hint of an empty search", line)
	}

	got, _ = play(t, got, "tab")
	if line := tabsLine(got.View().Content); !strings.HasSuffix(line, "/ g") {
		t.Errorf("the tabs line back on Extensions is %q, want the kept filter", line)
	}
}

func TestSearch_TabDoesNotLeaveASearchBeingTyped(t *testing.T) {
	t.Parallel()

	got, _ := play(t, screenOf(t, english(t), twoVersions(), 80, 12), "/", "g", "tab")
	if got.tab != tabExtensions || !got.position().search.typing {
		t.Errorf("tab while typing left the tab %v and typing %v, want Extensions and still typing", got.tab, got.position().search.typing)
	}
}
