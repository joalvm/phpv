package matrix

import (
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/phpini"
)

// checkShown fails the test when frame lacks one of the names of wantIn or
// holds one of wantOut, after the keys.
func checkShown(t *testing.T, frame string, keys, wantIn, wantOut []string) {
	t.Helper()

	for _, want := range wantIn {
		if !strings.Contains(frame, want) {
			t.Errorf("the frame after %v lacks %s:\n%s", keys, want, frame)
		}
	}

	for _, not := range wantOut {
		if strings.Contains(frame, not) {
			t.Errorf("the frame after %v shows %s, want it scrolled out:\n%s", keys, not, frame)
		}
	}
}

func TestCursor_TheCursorMovesBetweenRowsAndColumns(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		keys         []string
		wantRow      int
		wantColumn   int
		wantInFrame  []string
		wantNotShown []string
	}{
		{"it_starts_on_the_first_row_of_the_global_column", nil, 0, 0, []string{"e01", "e04"}, []string{"e05"}},
		{"down_moves_one_row", []string{"down", "down"}, 2, 0, []string{"e01"}, nil},
		{"up_at_the_first_row_stays", []string{"up"}, 0, 0, []string{"e01"}, nil},
		{"the_rows_scroll_when_the_cursor_leaves_them", []string{"down", "down", "down", "down", "down"}, 5, 0, []string{"e06", "e03"}, []string{"e01", "e02"}},
		{"end_goes_to_the_last_row", []string{"end"}, 11, 0, []string{"e12", "e09"}, []string{"e01", "e08"}},
		{"down_at_the_last_row_stays", []string{"end", "down"}, 11, 0, []string{"e12"}, nil},
		{"home_goes_back_to_the_first_row", []string{"end", "home"}, 0, 0, []string{"e01", "e04"}, []string{"e12"}},
		{"pgdown_moves_a_page", []string{"pgdown"}, 4, 0, []string{"e05"}, []string{"e01"}},
		{"pgup_moves_a_page_back", []string{"pgdown", "pgdown", "pgup"}, 4, 0, []string{"e05"}, []string{"e12"}},
		{"pgdown_stops_at_the_last_row", []string{"pgdown", "pgdown", "pgdown", "pgdown"}, 11, 0, []string{"e12"}, nil},
		{"right_moves_to_the_versions", []string{"right", "right"}, 0, 2, nil, nil},
		{"right_stops_at_the_last_column", []string{"right", "right", "right", "right"}, 0, 2, nil, nil},
		{"left_at_the_global_column_stays", []string{"left"}, 0, 0, nil, nil},
		{"the_column_stays_while_the_row_changes", []string{"right", "down", "down"}, 2, 1, nil, nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			// The room of 5 lines is the head of the grid and four rows.
			got := play(t, screenOf(t, english(t), manyRows(), 80, 5), test.keys...)

			if pos := got.position(); pos.row != test.wantRow || pos.col != test.wantColumn {
				t.Errorf("after %v the cursor is on row %d, column %d, want row %d, column %d", test.keys, pos.row, pos.col, test.wantRow, test.wantColumn)
			}

			checkShown(t, got.View().Content, test.keys, test.wantInFrame, test.wantNotShown)
		})
	}
}

func TestCursor_AResizeKeepsTheCursorOnScreen(t *testing.T) {
	t.Parallel()

	got := play(t, screenOf(t, english(t), manyRows(), 80, 20), "end")
	if frame := got.View().Content; !strings.Contains(frame, "e12") || !strings.Contains(frame, "e01") {
		t.Fatalf("the frame at 20 rows lacks e01 or e12:\n%s", frame)
	}

	if frame := got.Resize(80, 5).View().Content; !strings.Contains(frame, "e12") || strings.Contains(frame, "e01") {
		t.Errorf("the frame after a resize to 5 lines lost the cursor or kept the first row:\n%s", frame)
	}
}

func TestCursor_WithNoRowsTheCursorStaysPut(t *testing.T) {
	t.Parallel()

	empty := phpini.ExtensionMatrix{Versions: []string{"8.5"}}

	got := play(t, screenOf(t, english(t), empty, 80, 5), "down", "pgdown", "end", "up", "home", "space", "right")
	if pos := got.position(); pos.row != 0 || pos.col != 1 {
		t.Errorf("with no row the cursor is on row %d, column %d, want row 0, column 1", pos.row, pos.col)
	}
}
