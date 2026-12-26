package console

import (
	"strings"
)

// Cell is one cell of a table: its text and its tone.
type Cell struct {
	Text string
	Tone Tone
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

			widths[i] = max(widths[i], Width(cell.Text))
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

		line.WriteString(c.stdout.paintTone(cell.Tone, cell.Text))

		if i < len(row)-1 {
			line.WriteString(strings.Repeat(" ", widths[i]-Width(cell.Text)))
		}
	}

	return strings.TrimRight(line.String(), " ")
}
