package picker

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestModel_RowsInSight(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		rows   int
		header bool
		height int
		want   int
	}{
		{name: "height_not_known_yet", rows: 30, height: 0, want: 12},
		{name: "a_tall_terminal", rows: 30, height: 50, want: 12},
		{name: "just_enough_for_twelve", rows: 30, height: 18, want: 12},
		{name: "one_row_short_of_twelve", rows: 30, height: 17, want: 11},
		{name: "the_header_takes_a_line", rows: 30, header: true, height: 18, want: 11},
		{name: "a_short_terminal", rows: 30, height: 10, want: 4},
		{name: "one_row_at_least", rows: 30, height: 7, want: 1},
		{name: "one_row_at_least_in_a_tiny_terminal", rows: 30, height: 2, want: 1},
		{name: "fewer_rows_than_the_room", rows: 4, height: 50, want: 4},
		{name: "one_row", rows: 1, height: 50, want: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			opts := phpBox(t)
			opts.Rows = manyRows(tc.rows)

			if tc.header {
				opts.Header = cells("name", "detail")
			}

			m := newModel(opts, choiceOne)
			m.Update(tea.WindowSizeMsg{Width: 80, Height: tc.height})

			if got := m.visible(); got != tc.want {
				t.Errorf("%d rows in a terminal %d lines high show %d rows, want %d", tc.rows, tc.height, got, tc.want)
			}
		})
	}
}

func TestModel_TheRowsFillTheRoomThatAMarkGives(t *testing.T) {
	t.Parallel()

	opts := extensionsBox(t)
	opts.Rows = manyRows(12)

	// Where the keys take one line less with no row marked, the box shows one
	// row more, with the cursor at the last one.
	for width := 20; width <= 90; width++ {
		m := newModel(opts, choiceSeveral)
		m.Update(tea.WindowSizeMsg{Width: width, Height: 14})
		play(m, append(repeat("down", 12), "a", "a", "space")...)

		for _, name := range []string{"a", "a"} {
			play(m, name)

			if m.first+m.visible() > len(m.opts.Rows) || m.cursor >= m.first+m.visible() {
				t.Fatalf("in %d columns the box shows %d rows from row %d of %d, with the cursor at row %d", width, m.visible(), m.first, len(m.opts.Rows), m.cursor)
			}
		}
	}
}

func TestModel_TheCursorStaysInSight(t *testing.T) {
	t.Parallel()

	opts := phpBox(t)
	opts.Rows = manyRows(30)
	opts.Start = 0

	m := newModel(opts, choiceOne)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	inSight := func(step string) {
		t.Helper()

		if m.cursor < m.first || m.cursor >= m.first+m.visible() {
			t.Errorf("%s: the cursor is on row %d and the box shows rows %d to %d", step, m.cursor, m.first, m.first+m.visible()-1)
		}
	}

	for range 29 {
		play(m, "down")
		inSight("going down")
	}

	if m.first != 18 {
		t.Errorf("at the last of 30 rows the box starts at row %d, want 18", m.first)
	}

	m.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	inSight("a terminal that gets shorter")

	if m.visible() != 4 || m.first != 26 {
		t.Errorf("in 10 lines the box shows %d rows from row %d, want 4 from row 26", m.visible(), m.first)
	}

	for range 29 {
		play(m, "up")
		inSight("going up")
	}

	if m.first != 0 {
		t.Errorf("at the first row the box starts at row %d, want 0", m.first)
	}

	m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	play(m, "down", "down")
	inSight("a terminal that gets taller")
}

func TestModel_ATallerTerminalShowsMoreRowsFromTheTop(t *testing.T) {
	t.Parallel()

	opts := phpBox(t)
	opts.Rows = manyRows(30)
	opts.Start = 25

	m := newModel(opts, choiceOne)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 9})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 50})

	if m.first+m.visible() > 30 || m.cursor < m.first || m.cursor >= m.first+m.visible() {
		t.Errorf("rows %d to %d shown with the cursor on %d of 30", m.first, m.first+m.visible()-1, m.cursor)
	}
}
