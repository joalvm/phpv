package picker

import (
	"maps"
	"slices"

	"github.com/joalvm/phpv/internal/console"
)

// Box is a box that its caller draws and feeds with keys, inside a screen that
// has a program of its own: it holds the state of a box and none of the
// terminal, so it needs no Stdin and no Stdout. A Box is a value: each method
// that changes it returns the new one and leaves the one it was called on, as a
// model of Bubble Tea does. It needs at least one row to draw anything.
type Box struct {
	m model
}

// NewOne returns a box where the cursor takes one row, with the cursor on the
// row that opts names.
func NewOne(opts Options) Box {
	return Box{m: *newModel(opts, choiceOne)}
}

// NewSeveral returns a box where space marks the row of the cursor and a marks
// them all, with the rows marked that opts says.
func NewSeveral(opts Options) Box {
	return Box{m: *newModel(opts, choiceSeveral)}
}

// empty reports whether the box has no row: it draws nothing and takes no key.
func (b Box) empty() bool {
	return len(b.m.opts.Rows) == 0
}

// Fit returns the box in a terminal of columns columns, with room for rows of
// its rows at a time, which is as many as the screen gives it and not the 12 at
// most that a box in a command shows. The box scrolls to keep the cursor in
// sight.
func (b Box) Fit(columns, rows int) Box {
	b.m.width, b.m.limit = columns, max(rows, 1)
	b.m.scroll()

	return b
}

// Move returns the box with the cursor step rows down, or up when step is
// negative. It stops at the first and at the last row.
func (b Box) Move(step int) Box {
	b.m.move(step)
	b.m.scroll()

	return b
}

// Mark returns the box with the row of the cursor marked, or unmarked, when the
// box takes several and the row is free.
func (b Box) Mark() Box {
	if b.empty() {
		return b
	}

	b.m.marked = slices.Clone(b.m.marked)
	b.m.mark()

	return b
}

// MarkAll returns the box with every free row marked, or with none marked when
// every one was.
func (b Box) MarkAll() Box {
	b.m.marked = slices.Clone(b.m.marked)
	b.m.markAll()

	return b
}

// Replace returns the box with cell as the last cell of row i, in the place of
// what the row shows, like the bar of a download. The columns stay where the
// cells of the row gave them, so nothing in the box moves.
func (b Box) Replace(i int, cell console.Cell) Box {
	if i < 0 || i >= len(b.m.opts.Rows) {
		return b
	}

	b.m.standing = maps.Clone(b.m.standing)
	if b.m.standing == nil {
		b.m.standing = map[int]console.Cell{}
	}

	b.m.standing[i] = cell

	return b
}

// Len returns how many rows the box has, in sight or not.
func (b Box) Len() int {
	return len(b.m.opts.Rows)
}

// Cursor returns the row where the cursor is.
func (b Box) Cursor() int {
	return b.m.cursor
}

// Marked returns the rows that are marked, in order.
func (b Box) Marked() []int {
	return b.m.markedRows()
}

// Visible returns how many rows the box shows now.
func (b Box) Visible() int {
	return b.m.visible()
}

// Scrolls reports whether some rows are out of sight, so the user needs the
// arrows to reach them.
func (b Box) Scrolls() bool {
	return b.m.visible() < len(b.m.opts.Rows)
}

// Width returns how many columns column i of the box takes, as the cells of its
// rows lay it out.
func (b Box) Width(i int) int {
	return b.m.layout().Width(i)
}

// Lines returns the lines of the frame: its top, the titles of the columns,
// the rows in sight and its bottom. The line of the detail and the ones of the
// keys are the caller's.
func (b Box) Lines() []string {
	if b.empty() {
		return nil
	}

	return b.m.frameLines(painter{color: b.m.opts.Color, lines: console.ToneAccent})
}

// Detail returns the line for the row of the cursor, as the box paints it, which
// goes below the frame, or an empty line when the row has none.
func (b Box) Detail() string {
	if b.empty() {
		return ""
	}

	return painter{color: b.m.opts.Color, lines: console.ToneAccent}.faint(b.m.detailLine())
}

// Enter returns the hint of the enter key for the rows that are marked now, or
// nothing when the box has none.
func (b Box) Enter() string {
	if b.m.opts.Enter == nil {
		return ""
	}

	return b.m.opts.Enter(b.m.state())
}
