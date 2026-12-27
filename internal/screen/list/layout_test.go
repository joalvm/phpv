package list

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/console"
)

func TestNewLayout_WidthsOfTheColumns(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		header   []console.Cell
		rows     [][]console.Cell
		minimums []int
		area     int
		want     Layout
	}{
		{
			name: "each_column_is_as_wide_as_its_widest_cell_and_takes_half_of_the_rest",
			rows: [][]console.Cell{cells("ab", "abcdef"), cells("abcd", "a")},
			area: 40,
			want: Layout{widths: []int{4 + 14, 6 + 14}},
		},
		{
			name:   "the_header_counts",
			header: cells("extension", "x"),
			rows:   [][]console.Cell{cells("ab", "abc")},
			area:   40,
			want:   Layout{widths: []int{9 + 13, 3 + 13}},
		},
		{
			name:     "a_minimum_makes_a_column_wider",
			rows:     [][]console.Cell{cells("ab", "abc")},
			minimums: []int{10, 2},
			area:     40,
			want:     Layout{widths: []int{10 + 13, 3 + 12}},
		},
		{
			name:     "a_minimum_never_makes_a_column_narrower",
			rows:     [][]console.Cell{cells("abcdefgh")},
			minimums: []int{3},
			area:     40,
			want:     Layout{widths: []int{40}},
		},
		{
			name:     "more_minimums_than_columns_add_nothing",
			rows:     [][]console.Cell{cells("ab")},
			minimums: []int{3, 9, 9},
			area:     40,
			want:     Layout{widths: []int{40}},
		},
		{
			name: "a_row_with_fewer_cells_than_the_others",
			rows: [][]console.Cell{cells("a"), cells("b", "c", "d"), nil},
			area: 40,
			want: Layout{widths: []int{12, 12, 12}},
		},
		{
			name: "the_widest_column_shrinks_first",
			rows: [][]console.Cell{cells("short", "a very long cell indeed, much longer than the box")},
			area: 20,
			want: Layout{widths: []int{5, 13}},
		},
		{
			name: "columns_as_wide_as_each_other_shrink_by_turns",
			rows: [][]console.Cell{cells("aaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbb")},
			area: 20,
			want: Layout{widths: []int{9, 9}},
		},
		{
			name:     "the_minimums_shrink_too",
			rows:     [][]console.Cell{cells("a", "b")},
			minimums: []int{30, 30},
			area:     20,
			want:     Layout{widths: []int{9, 9}},
		},
		{
			name:     "what_a_minimum_adds_goes_before_a_cell_is_cut",
			rows:     [][]console.Cell{cells("x", "a note of twenty-five chars", "ok")},
			minimums: []int{1, 1, 22},
			area:     40,
			want:     Layout{widths: []int{1, 27, 8}},
		},
		{
			name: "columns_that_cannot_fit_even_with_one_character_are_dropped",
			rows: [][]console.Cell{cells("aaaa", "bbbb", "cccc", "dddd")},
			area: 8,
			want: Layout{widths: []int{2, 1, 1}},
		},
		{
			name: "one_cell_is_never_left_without_a_column",
			rows: [][]console.Cell{cells("aaaa", "bbbb")},
			area: 1,
			want: Layout{widths: []int{1}},
		},
		{
			name: "rows_with_no_cells",
			rows: [][]console.Cell{nil, nil},
			area: 20,
			want: Layout{widths: []int{20}},
		},
		{
			name: "letters_count_once",
			rows: [][]console.Cell{cells("ñandú")},
			area: 20,
			want: Layout{widths: []int{20}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := NewLayout(tc.header, tc.rows, tc.minimums, tc.area)

			if diff := cmp.Diff(tc.want, got, cmp.AllowUnexported(Layout{}), cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("NewLayout in %d columns (-want +got):\n%s", tc.area, diff)
			}
		})
	}
}

func TestFit_CutsWithAnEllipsis(t *testing.T) {
	t.Parallel()

	tests := []struct {
		text  string
		width int
		want  string
	}{
		{text: "abc", width: 3, want: "abc"},
		{text: "abc", width: 5, want: "abc"},
		{text: "abcd", width: 3, want: "ab…"},
		{text: "abcd", width: 1, want: "…"},
		{text: "abcd", width: 0, want: ""},
		{text: "abcd", width: -3, want: ""},
		{text: "", width: 3, want: ""},
		{text: "ñandú", width: 5, want: "ñandú"},
		{text: "ñandú", width: 4, want: "ñan…"},
		{text: "abc…", width: 4, want: "abc…"},
		{text: "abc…d", width: 4, want: "abc…"},
		{text: "…", width: 1, want: "…"},
		{text: "日本語", width: 6, want: "日本語"},
		{text: "日本語", width: 5, want: "日本…"},
		{text: "日本語", width: 4, want: "日…"},
		{text: "日本語", width: 2, want: "…"},
	}

	for _, tc := range tests {
		if got := fit(tc.text, tc.width); got != tc.want {
			t.Errorf("fit(%q, %d) = %q, want %q", tc.text, tc.width, got, tc.want)
		}
	}
}

func TestLayout_WidthOfAColumn(t *testing.T) {
	t.Parallel()

	grid := NewLayout(nil, [][]console.Cell{cells("ab", "abcdef")}, nil, 20)

	tests := []struct {
		column, want int
	}{
		{column: 0, want: 2 + 5},
		{column: 1, want: 6 + 5},
		{column: 2, want: 0},
		{column: -1, want: 0},
	}

	for _, tt := range tests {
		if got := grid.Width(tt.column); got != tt.want {
			t.Errorf("Width(%d) = %d, want %d", tt.column, got, tt.want)
		}
	}
}

// cells returns a row of plain cells with texts.
func cells(texts ...string) []console.Cell {
	row := make([]console.Cell, len(texts))
	for i, text := range texts {
		row[i] = console.Cell{Text: text}
	}

	return row
}
