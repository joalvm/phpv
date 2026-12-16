package picker

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/google/go-cmp/cmp"
)

func TestModel_ChooseOneKeys(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		keys        []string
		wantOutcome outcome
		wantResult  Result
	}{
		{
			name:        "arrows_move_and_enter_takes_the_row_of_the_cursor",
			keys:        []string{"up", "enter"},
			wantOutcome: finished,
			wantResult:  Result{Answer: Chosen, Rows: []int{2}, Cursor: 2},
		},
		{
			name:        "enter_takes_the_row_that_is_already_there",
			keys:        []string{"up", "up", "enter"},
			wantOutcome: finished,
			wantResult:  Result{Answer: Chosen, Rows: []int{1}, Cursor: 1},
		},
		{
			name:        "up_on_the_first_row_stays_there",
			keys:        []string{"up", "up", "up", "up", "up", "enter"},
			wantOutcome: finished,
			wantResult:  Result{Answer: Chosen, Rows: []int{0}, Cursor: 0},
		},
		{
			name:        "down_on_the_last_row_stays_there",
			keys:        []string{"down", "down", "enter"},
			wantOutcome: finished,
			wantResult:  Result{Answer: Chosen, Rows: []int{3}, Cursor: 3},
		},
		{
			name:        "esc_leaves_with_nothing",
			keys:        []string{"up", "esc"},
			wantOutcome: left,
			wantResult:  Result{Answer: Left, Cursor: 2},
		},
		{
			name:        "space_and_a_mark_nothing_when_choosing_one",
			keys:        []string{"space", "a", "enter"},
			wantOutcome: finished,
			wantResult:  Result{Answer: Chosen, Rows: []int{3}, Cursor: 3},
		},
		{
			name:        "the_extra_key_is_an_answer_with_no_rows",
			keys:        []string{"up", "v"},
			wantOutcome: key,
			wantResult:  Result{Answer: Key, Cursor: 2},
		},
		{
			name:        "a_key_after_the_answer_changes_nothing",
			keys:        []string{"esc", "up", "enter"},
			wantOutcome: left,
			wantResult:  Result{Answer: Left, Cursor: 3},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			opts := phpBox(t)
			opts.ExtraKey = "v"
			m := newModel(opts, choiceOne)

			play(m, tc.keys...)

			if m.outcome != tc.wantOutcome {
				t.Errorf("after %v the outcome is %d, want %d", tc.keys, m.outcome, tc.wantOutcome)
			}

			if diff := cmp.Diff(tc.wantResult, m.result()); diff != "" {
				t.Errorf("after %v, result differs (-want +got):\n%s", tc.keys, diff)
			}
		})
	}
}

func TestModel_CtrlCInterrupts(t *testing.T) {
	t.Parallel()

	for _, choose := range []choice{choiceOne, choiceSeveral} {
		m := newModel(extensionsBox(t), choose)

		play(m, "down", "ctrl+c")

		if m.outcome != interrupted {
			t.Errorf("choice %d: after ctrl+c the outcome is %d, want %d", choose, m.outcome, interrupted)
		}

		play(m, "enter")

		if m.outcome != interrupted {
			t.Errorf("choice %d: enter after ctrl+c changed the outcome to %d", choose, m.outcome)
		}
	}
}

func TestModel_KeysThatMeanNothingChangeNothing(t *testing.T) {
	t.Parallel()

	for _, choose := range []choice{choiceOne, choiceSeveral} {
		for _, name := range []string{"0", "1", "2", "9", "x", "z", "A", "j", "k", "q", "tab", "left", "right", "v"} {
			opts := extensionsBox(t)
			opts.ExtraKey = ""
			m := newModel(opts, choose)
			before := slices.Clone(m.marked)

			cmd := play(m, name)

			if m.outcome != running || m.cursor != 0 || cmd != nil {
				t.Errorf("choice %d, key %q: outcome %d, cursor %d, command %v; want it running at row 0 with no command",
					choose, name, m.outcome, m.cursor, cmd != nil)
			}

			if diff := cmp.Diff(before, m.marked); diff != "" {
				t.Errorf("choice %d, key %q changed the marks (-want +got):\n%s", choose, name, diff)
			}
		}
	}
}

func TestModel_AKeyWithNoNameIsNotTheExtraKeyOfABoxWithNone(t *testing.T) {
	t.Parallel()

	nameless := tea.KeyPressMsg{Code: tea.KeyExtended}
	if name := nameless.String(); name != "" {
		t.Fatalf("an extended key with no text is named %q, want no name: the test needs one", name)
	}

	opts := extensionsBox(t)
	opts.ExtraKey = ""
	m := newModel(opts, choiceSeveral)

	if _, cmd := m.Update(nameless); m.outcome != running || cmd != nil {
		t.Errorf("a key with no name left outcome %d and command %v, want the box running with no command", m.outcome, cmd != nil)
	}
}

func TestModel_ChooseSeveralStartsAsTheRowsSay(t *testing.T) {
	t.Parallel()

	opts := extensionsBox(t)
	opts.Rows[2].Marked = true
	opts.Rows[3].Marked = true
	opts.Rows[3].Mark = MarkWarning

	m := newModel(opts, choiceSeveral)

	want := []bool{true, true, false, false}
	if diff := cmp.Diff(want, m.marked); diff != "" {
		t.Errorf("a row that is not free starts marked (-want +got):\n%s", diff)
	}
}

func TestModel_ChooseSeveralKeys(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		start      []bool
		keys       []string
		wantMarked []bool
		wantResult Result
	}{
		{
			name:       "space_marks_a_free_row_and_again_unmarks_it",
			start:      []bool{false, false, false, false},
			keys:       []string{"space", "down", "space", "space", "enter"},
			wantMarked: []bool{true, false, false, false},
			wantResult: Result{Answer: Chosen, Rows: []int{0}, Cursor: 1},
		},
		{
			name:       "space_does_nothing_on_a_row_that_is_already_there",
			start:      []bool{false, false, false, false},
			keys:       []string{"down", "down", "space", "enter"},
			wantMarked: []bool{false, false, false, false},
			wantResult: Result{Answer: Left, Cursor: 2},
		},
		{
			name:       "space_does_nothing_on_a_row_with_a_warning",
			start:      []bool{false, false, false, false},
			keys:       []string{"down", "down", "down", "space", "enter"},
			wantMarked: []bool{false, false, false, false},
			wantResult: Result{Answer: Left, Cursor: 3},
		},
		{
			name:       "a_with_every_free_row_marked_unmarks_them_all",
			start:      []bool{true, true, false, false},
			keys:       []string{"a", "enter"},
			wantMarked: []bool{false, false, false, false},
			wantResult: Result{Answer: Left, Cursor: 0},
		},
		{
			name:       "a_with_some_rows_marked_marks_every_free_row",
			start:      []bool{true, false, false, false},
			keys:       []string{"a", "enter"},
			wantMarked: []bool{true, true, false, false},
			wantResult: Result{Answer: Chosen, Rows: []int{0, 1}, Cursor: 0},
		},
		{
			name:       "a_with_none_marked_marks_every_free_row",
			start:      []bool{false, false, false, false},
			keys:       []string{"a", "enter"},
			wantMarked: []bool{true, true, false, false},
			wantResult: Result{Answer: Chosen, Rows: []int{0, 1}, Cursor: 0},
		},
		{
			name:       "enter_with_none_marked_leaves_as_esc_does",
			start:      []bool{false, false, false, false},
			keys:       []string{"down", "enter"},
			wantMarked: []bool{false, false, false, false},
			wantResult: Result{Answer: Left, Cursor: 1},
		},
		{
			name:       "enter_takes_the_marked_rows_in_order",
			start:      []bool{false, true, false, false},
			keys:       []string{"space", "enter"},
			wantMarked: []bool{true, true, false, false},
			wantResult: Result{Answer: Chosen, Rows: []int{0, 1}, Cursor: 0},
		},
		{
			name:       "esc_leaves_though_rows_are_marked",
			start:      []bool{true, true, false, false},
			keys:       []string{"esc"},
			wantMarked: []bool{true, true, false, false},
			wantResult: Result{Answer: Left, Cursor: 0},
		},
		{
			name:       "the_extra_key_gives_the_marks_of_that_moment",
			start:      []bool{true, true, false, false},
			keys:       []string{"down", "space", "v"},
			wantMarked: []bool{true, false, false, false},
			wantResult: Result{Answer: Key, Rows: []int{0}, Cursor: 1},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			opts := extensionsBox(t)
			for i := range opts.Rows {
				opts.Rows[i].Marked = tc.start[i]
			}

			m := newModel(opts, choiceSeveral)

			play(m, tc.keys...)

			if diff := cmp.Diff(tc.wantMarked, m.marked); diff != "" {
				t.Errorf("after %v, marks differ (-want +got):\n%s", tc.keys, diff)
			}

			if diff := cmp.Diff(tc.wantResult, m.result()); diff != "" {
				t.Errorf("after %v, result differs (-want +got):\n%s", tc.keys, diff)
			}
		})
	}
}

func TestModel_AGroupWithNoFreeRowsMarksNothing(t *testing.T) {
	t.Parallel()

	opts := extensionsBox(t)
	opts.Rows = opts.Rows[2:]

	m := newModel(opts, choiceSeveral)
	play(m, "a", "space", "enter")

	if m.outcome != left || len(m.result().Rows) != 0 {
		t.Errorf("a box of rows that cannot change ended as %d with %v, want left with no rows", m.outcome, m.result().Rows)
	}
}

func TestModel_TheAnswerQuitsTheProgram(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"enter", "esc", "ctrl+c", "v"} {
		opts := phpBox(t)
		opts.ExtraKey = "v"
		m := newModel(opts, choiceOne)

		cmd := play(m, name)
		if cmd == nil {
			t.Errorf("after %q the model gave no command, want tea.Quit", name)

			continue
		}

		if _, quit := cmd().(tea.QuitMsg); !quit {
			t.Errorf("after %q the command gave %T, want tea.QuitMsg", name, cmd())
		}
	}

	m := newModel(phpBox(t), choiceOne)
	if _, cmd := m.Update(press("up")); cmd != nil {
		t.Errorf("a key that moves the cursor gave a command, want none")
	}
}

func TestModel_TheEndOfContextOrInputInterrupts(t *testing.T) {
	t.Parallel()

	m := newModel(phpBox(t), choiceOne)

	_, cmd := m.Update(interruptMsg{})

	if m.outcome != interrupted {
		t.Errorf("after interruptMsg the outcome is %d, want %d", m.outcome, interrupted)
	}

	if cmd == nil {
		t.Fatal("after interruptMsg the model gave no command, want tea.Quit")
	}

	if _, quit := cmd().(tea.QuitMsg); !quit {
		t.Errorf("after interruptMsg the command gave %T, want tea.QuitMsg", cmd())
	}
}

func TestModel_TheEndOfContextAfterAnAnswerChangesNothing(t *testing.T) {
	t.Parallel()

	m := newModel(phpBox(t), choiceOne)
	play(m, "enter")

	m.Update(interruptMsg{})

	if m.outcome != finished {
		t.Errorf("an interruption after enter changed the outcome to %d, want %d", m.outcome, finished)
	}
}

func TestNewModel_StartRowStaysInsideTheBox(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		start int
		want  int
	}{
		{name: "inside", start: 2, want: 2},
		{name: "first", start: 0, want: 0},
		{name: "last", start: 3, want: 3},
		{name: "below_zero", start: -4, want: 0},
		{name: "past_the_last", start: 99, want: 3},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			opts := phpBox(t)
			opts.Start = tc.start

			if got := newModel(opts, choiceOne).cursor; got != tc.want {
				t.Errorf("Start %d put the cursor on row %d, want %d", tc.start, got, tc.want)
			}
		})
	}
}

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
			m.Update(tea.WindowSizeMsg{Width: 79, Height: tc.height})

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
	m.Update(tea.WindowSizeMsg{Width: 79, Height: 24})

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

	m.Update(tea.WindowSizeMsg{Width: 79, Height: 10})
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

	m.Update(tea.WindowSizeMsg{Width: 79, Height: 40})
	play(m, "down", "down")
	inSight("a terminal that gets taller")
}

func TestModel_ATallerTerminalShowsMoreRowsFromTheTop(t *testing.T) {
	t.Parallel()

	opts := phpBox(t)
	opts.Rows = manyRows(30)
	opts.Start = 25

	m := newModel(opts, choiceOne)
	m.Update(tea.WindowSizeMsg{Width: 79, Height: 9})
	m.Update(tea.WindowSizeMsg{Width: 79, Height: 50})

	if m.first+m.visible() > 30 || m.cursor < m.first || m.cursor >= m.first+m.visible() {
		t.Errorf("rows %d to %d shown with the cursor on %d of 30", m.first, m.first+m.visible()-1, m.cursor)
	}
}
