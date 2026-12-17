package picker

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

func TestBox_DrawsTheFrameThatTheProgramDraws(t *testing.T) {
	t.Parallel()

	opts := extensionsBox(t)
	box := NewSeveral(opts).Fit(80, 12)
	program := shown(resized(opts, choiceSeveral, 80, 24))

	got := box.Lines()
	if diff := cmp.Diff(program[:len(got)], got); diff != "" {
		t.Errorf("Lines() differs from the first lines of the program (-program +box):\n%s", diff)
	}

	if len(got) != 2+len(opts.Rows)+1 {
		t.Errorf("Lines() has %d lines, want the top, the titles, %d rows and the bottom", len(got), len(opts.Rows))
	}
}

func TestBox_APressGivesANewBoxAndLeavesTheOneItCameFrom(t *testing.T) {
	t.Parallel()

	first := NewSeveral(extensionsBox(t))

	moved := first.Move(1)
	unmarked := moved.Mark()

	tests := []struct {
		name       string
		box        Box
		wantCursor int
		wantMarked []int
	}{
		{name: "the_box_it_came_from", box: first, wantCursor: 0, wantMarked: []int{0, 1}},
		{name: "moved", box: moved, wantCursor: 1, wantMarked: []int{0, 1}},
		{name: "moved_and_unmarked", box: unmarked, wantCursor: 1, wantMarked: []int{0}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.box.Cursor(); got != tc.wantCursor {
				t.Errorf("Cursor() = %d, want %d", got, tc.wantCursor)
			}

			if diff := cmp.Diff(tc.wantMarked, tc.box.Marked()); diff != "" {
				t.Errorf("Marked() differs (-want +got):\n%s", diff)
			}
		})
	}
}

func TestBox_MoveStopsAtTheFirstAndTheLastRow(t *testing.T) {
	t.Parallel()

	box := NewSeveral(extensionsBox(t))

	if got := box.Move(-9).Cursor(); got != 0 {
		t.Errorf("Move(-9) from the first row puts the cursor on %d, want 0", got)
	}

	if got := box.Move(99).Cursor(); got != 3 {
		t.Errorf("Move(99) puts the cursor on %d, want the last row, 3", got)
	}

	if got := box.Len(); got != 4 {
		t.Errorf("Len() = %d, want the 4 rows of the box, whatever the cursor", got)
	}
}

func TestBox_MarkAllMarksTheFreeRowsAndThenUnmarksThem(t *testing.T) {
	t.Parallel()

	box := NewSeveral(extensionsBox(t)).Mark()

	all := box.MarkAll()
	if diff := cmp.Diff([]int{0, 1}, all.Marked()); diff != "" {
		t.Errorf("MarkAll() marks (-want +got):\n%s", diff)
	}

	if got := all.MarkAll().Marked(); len(got) != 0 {
		t.Errorf("MarkAll() with every free row marked leaves %v marked, want none", got)
	}
}

func TestBox_ABoxThatChoosesOneMarksNothing(t *testing.T) {
	t.Parallel()

	box := NewOne(phpBox(t)).Mark().MarkAll()

	if got := box.Marked(); len(got) != 0 {
		t.Errorf("Marked() = %v, want none: space and a mean nothing in a box that takes one row", got)
	}
}

func TestBox_ShowsTheRowsThatTheScreenGivesItAndKeepsTheCursorAmongThem(t *testing.T) {
	t.Parallel()

	opts := Options{Question: "Rows", Rows: manyRows(30), Widths: []int{8, 12}, Translator: words(t, i18n.English)}
	box := NewOne(opts).Fit(80, 5)

	if got := box.Visible(); got != 5 {
		t.Errorf("Visible() = %d, want the 5 rows that Fit gave", got)
	}

	if !box.Scrolls() {
		t.Error("Scrolls() = false, want true: 30 rows do not fit in 5")
	}

	lines := box.Move(20).Lines()
	if !slices.ContainsFunc(lines, func(line string) bool { return strings.Contains(line, "row 21") }) {
		t.Errorf("the box with the cursor on row 21 shows:\n%v\nwant the row of the cursor in sight", lines)
	}

	if got := len(lines); got != 5+2 {
		t.Errorf("the box has %d lines, want its 5 rows between the top and the bottom", got)
	}

	if NewOne(opts).Fit(80, 40).Scrolls() {
		t.Error("Scrolls() = true, want false: 30 rows fit in 40")
	}
}

func TestBox_ShowsAsManyRowsAsItIsGivenWithNoLimitOfItsOwn(t *testing.T) {
	t.Parallel()

	box := NewOne(Options{Question: "Rows", Rows: manyRows(30), Translator: words(t, i18n.English)}).Fit(80, 30)

	if got := box.Visible(); got != 30 {
		t.Errorf("Visible() = %d, want the 30 rows that it was given room for", got)
	}
}

func TestBox_ARowThatIsReplacedShowsTheCellAndKeepsTheColumnsWhereTheyWere(t *testing.T) {
	t.Parallel()

	box := NewOne(phpBox(t)).Fit(80, 12)
	replaced := box.Replace(3, console.Cell{Text: "███████░░░░░ 56 %"})

	before, after := box.Lines(), replaced.Lines()

	if !strings.Contains(after[4], "███████░░░░░ 56 %") {
		t.Errorf("the replaced row is %q, want its last cell to be the bar", after[4])
	}

	for i := range before {
		if console.Width(before[i]) != console.Width(after[i]) {
			t.Errorf("line %d is %d columns wide with the bar and %d without it", i, console.Width(after[i]), console.Width(before[i]))
		}
	}

	if box.Width(3) != replaced.Width(3) {
		t.Errorf("Width(3) = %d with the bar and %d without it, want the same", replaced.Width(3), box.Width(3))
	}

	if got := box.Width(3); got != 22 {
		t.Errorf("Width(3) = %d, want 22: the last column of the box of PHP", got)
	}
}

func TestBox_TheDetailAndTheHintOfEnterFollowTheRowAndTheMarks(t *testing.T) {
	t.Parallel()

	box := NewSeveral(extensionsBox(t)).Fit(80, 12)

	if got, want := box.Detail(), "  gd: asked for by phpoffice/phpspreadsheet and intervention/image"; got != want {
		t.Errorf("Detail() = %q, want %q", got, want)
	}

	if got := box.Move(1).Detail(); got != "" {
		t.Errorf("Detail() on a row with none = %q, want an empty line", got)
	}

	if got, want := box.Enter(), "enter turn on 2"; got != want {
		t.Errorf("Enter() = %q, want %q", got, want)
	}

	if got, want := box.Mark().Enter(), "enter turn on 1"; got != want {
		t.Errorf("Enter() after a mark = %q, want %q", got, want)
	}

	if got := NewOne(Options{Rows: manyRows(1)}).Enter(); got != "" {
		t.Errorf("Enter() of a box with no hint of enter = %q, want none", got)
	}
}

func TestBox_FollowsTheColumnsThatItIsGiven(t *testing.T) {
	t.Parallel()

	for _, columns := range []int{20, 50, 80, 160} {
		lines := NewSeveral(extensionsBox(t)).Fit(columns, 12).Lines()

		assertWholeFrame(t, "box", lines, max(columns-1, 12))
	}
}

func TestBox_WithNoRowsDrawsNothingAndTakesNoKey(t *testing.T) {
	t.Parallel()

	box := NewSeveral(Options{Question: "Empty"}).Fit(80, 12)

	if got := box.Lines(); len(got) != 0 {
		t.Errorf("Lines() = %v, want none", got)
	}

	if got := box.Mark().MarkAll().Move(1).Marked(); len(got) != 0 {
		t.Errorf("Marked() = %v after the keys, want none", got)
	}

	if got := box.Detail(); got != "" {
		t.Errorf("Detail() = %q, want none", got)
	}
}
