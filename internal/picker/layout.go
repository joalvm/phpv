package picker

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
)

// columnGap separates two columns of a box.
const columnGap = "  "

// Layout is how the cells of a table sit in the room that the frame leaves
// them: the width of each column.
type Layout struct {
	widths []int
}

// NewLayout returns the layout of rows and header in area columns. Each
// column is as wide as its widest cell, or as minimums says when that is
// wider, and the columns of the whole box share it, so scrolling moves
// none. When the columns do not fit, what a minimum adds to a column goes
// first, the widest of those columns a character at a time. Then the widest
// column shrinks, a character at a time, and the last columns go away when
// they would not fit even at one each. When room is left, every column takes an
// equal part of it, so the table fills the box in a terminal of any width.
func NewLayout(header []console.Cell, rows []Row, minimums []int, area int) Layout {
	cells := naturalWidths(header, rows, nil)
	widths := naturalWidths(header, rows, minimums)

	if len(widths) == 0 {
		return Layout{widths: []int{area}}
	}

	total := columnsWidth(widths)

	for total > area {
		var shrunk bool

		if widths, shrunk = shrink(widths, cells); !shrunk {
			break
		}

		total = columnsWidth(widths)
	}

	spread(widths, area-total)

	return Layout{widths: widths}
}

// spread gives room columns to widths, the same to each one, and the ones that
// are left over to the first columns.
func spread(widths []int, room int) {
	for i := range max(room, 0) {
		widths[i%len(widths)]++
	}
}

// shrink takes one character from the widest column that a minimum made wider
// than its cells, and when there is none from the widest column, or the last
// column when no column has a character to give. It reports false when it
// takes nothing: one column of one character is left.
func shrink(widths, cells []int) ([]int, bool) {
	if padded := widestAbove(widths, cells); padded >= 0 {
		widths[padded]--

		return widths, true
	}

	widest := widestColumn(widths)

	switch {
	case widths[widest] > 1:
		widths[widest]--
	case len(widths) > 1:
		widths = widths[:len(widths)-1]
	default:
		return widths, false
	}

	return widths, true
}

// naturalWidths returns the width that each column asks for.
func naturalWidths(header []console.Cell, rows []Row, minimums []int) []int {
	var widths []int

	grow := func(cells []console.Cell) {
		for i, cell := range cells {
			if i == len(widths) {
				widths = append(widths, 0)
			}

			widths[i] = max(widths[i], console.Width(cell.Text))
		}
	}

	grow(header)

	for _, row := range rows {
		grow(row.Cells)

		// The last column holds the cell of a row that is not marked too,
		// so marking a row never moves a column.
		if row.Unmarked.Text != "" && len(row.Cells) > 0 {
			grow(append(make([]console.Cell, len(row.Cells)-1), row.Unmarked))
		}
	}

	for i := range min(len(widths), len(minimums)) {
		widths[i] = max(widths[i], minimums[i])
	}

	return widths
}

// columnsWidth returns the width of columns of the given widths with the
// gaps between them.
func columnsWidth(widths []int) int {
	total := 0

	for _, width := range widths {
		total += width
	}

	return total + len(columnGap)*max(0, len(widths)-1)
}

// widestColumn returns the widest column, and the last of them when more
// than one is as wide.
func widestColumn(widths []int) int {
	widest := 0

	for i, width := range widths {
		if width >= widths[widest] {
			widest = i
		}
	}

	return widest
}

// widestAbove returns the widest column that is wider than its floor, and the
// last of them when more than one is as wide, or -1 when none is.
func widestAbove(widths, floors []int) int {
	widest := -1

	for i, width := range widths {
		if width > floors[i] && (widest < 0 || width >= widths[widest]) {
			widest = i
		}
	}

	return widest
}

// Width returns how many columns column i has, or 0 when the layout has none
// of that number.
func (l Layout) Width(i int) int {
	if i < 0 || i >= len(l.widths) {
		return 0
	}

	return l.widths[i]
}

// Line returns the cells of one row laid out in l, each painted as paint
// says, and the spaces that fill its column. A row with fewer cells than
// the box has columns leaves the rest empty.
func (l Layout) Line(cells []console.Cell, paint func(console.Cell) string) string {
	var line strings.Builder

	for i, width := range l.widths {
		if i > 0 {
			line.WriteString(columnGap)
		}

		var cell console.Cell
		if i < len(cells) {
			cell = cells[i]
		}

		cell.Text = fit(cell.Text, width)

		line.WriteString(paint(cell))
		line.WriteString(strings.Repeat(" ", width-console.Width(cell.Text)))
	}

	return line.String()
}

// fit returns text cut to width columns, with … as the last one when it had
// to cut.
func fit(text string, width int) string {
	return ansi.Truncate(text, max(0, width), "…")
}
