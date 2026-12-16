package picker

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
)

// columnGap separates two columns of a box.
const columnGap = "  "

// layout is how the cells of a box sit in the room that the frame leaves
// them: the width of each column, and the spaces left after the last one.
type layout struct {
	widths []int
	pad    int
}

// newLayout returns the layout of rows and header in area columns. Each
// column is as wide as its widest cell, or as minimums says when that is
// wider, and the columns of the whole box share it, so scrolling moves
// none. When the columns do not fit, the widest one shrinks, a column of
// the terminal at a time, and the last columns go away when they would not
// fit even at one each.
func newLayout(header []console.Cell, rows []Row, minimums []int, area int) layout {
	widths := naturalWidths(header, rows, minimums)
	total := columnsWidth(widths)

	for total > area {
		widest := widestColumn(widths)
		if widths[widest] > 1 {
			widths[widest]--
		} else if len(widths) > 1 {
			widths = widths[:len(widths)-1]
		} else {
			break
		}

		total = columnsWidth(widths)
	}

	return layout{widths: widths, pad: max(0, area-total)}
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

// line returns the cells of one row laid out in l, each painted as paint
// says, and then the spaces that fill the room. A row with fewer cells than
// the box has columns leaves the rest empty.
func (l layout) line(cells []console.Cell, paint func(console.Cell) string) string {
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

	line.WriteString(strings.Repeat(" ", l.pad))

	return line.String()
}

// fit returns text cut to width columns, with … as the last one when it had
// to cut.
func fit(text string, width int) string {
	return ansi.Truncate(text, max(0, width), "…")
}
