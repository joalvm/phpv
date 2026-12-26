package console

import (
	"strings"
)

// Cell is one cell of a table: its text and its tone, and the parts that
// follow it, each in a tone of its own, like a value after its mark.
type Cell struct {
	Text string
	Tone Tone
	Rest []Toned
}

// width returns how many columns of a terminal the parts of the cell take.
func (c Cell) width() int {
	width := Width(c.Text)
	for _, part := range c.Rest {
		width += Width(part.Text)
	}

	return width
}

// paintCell returns the parts of cell, each painted in its tone when the
// stream shows color.
func (s *stream) paintCell(cell Cell) string {
	painted := s.paintTone(cell.Tone, cell.Text)
	for _, part := range cell.Rest {
		painted += s.paintTone(part.Tone, part.Text)
	}

	return painted
}

// tableGap separates two columns of a table. The first column of a table
// leaves room for a name of nameWidth columns, and the others for a word of
// cellWidth, so tables with short names look alike.
const (
	tableGap  = "   "
	nameWidth = 11
	cellWidth = 5
)

// tableLines returns rows as the lines of a table, in columns as wide as their
// widest cell, in columns of a terminal. A row may have fewer cells than
// another.
func (c *Console) tableLines(rows [][]Cell) []string {
	widths := columnWidths(rows)
	for i, width := range widths {
		widths[i] = max(width, cellWidth)
		if i == 0 {
			widths[i] = max(width, nameWidth)
		}
	}

	lines := make([]string, len(rows))
	for i, row := range rows {
		lines[i] = c.tableLine(row, widths, tableGap)
	}

	return lines
}

// columnWidths returns the width of each column of rows: the most columns
// of a terminal that one of its cells takes.
func columnWidths(rows [][]Cell) []int {
	var widths []int

	for _, row := range rows {
		for i, cell := range row {
			if i == len(widths) {
				widths = append(widths, 0)
			}

			widths[i] = max(widths[i], cell.width())
		}
	}

	return widths
}

// tableLine returns row padded to widths, gap apart, and painted when color is
// on: the padding stays outside the sequence of a tone, so the columns line up
// by what shows. The last cell has no padding after it, and no line ends in a
// space.
func (c *Console) tableLine(row []Cell, widths []int, gap string) string {
	var line strings.Builder

	for i, cell := range row {
		if i > 0 {
			line.WriteString(gap)
		}

		line.WriteString(c.stdout.paintCell(cell))

		if i < len(row)-1 {
			line.WriteString(strings.Repeat(" ", widths[i]-cell.width()))
		}
	}

	return strings.TrimRight(line.String(), " ")
}
