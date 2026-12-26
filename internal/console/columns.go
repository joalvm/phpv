package console

import "github.com/charmbracelet/x/ansi"

// fitGap separates two columns of a table that Columns prints.
const fitGap = "  "

// Columns prints rows as a table as Table does, with two spaces between
// columns and each column at least as wide as its number in least says. No line
// grows past the width of the terminal: a cell is cut with an ellipsis where the
// line ends.
func (c *Console) Columns(rows [][]Cell, least ...int) error {
	if len(rows) == 0 {
		return nil
	}

	widths := columnWidths(rows)
	room := max(c.stdout.width()-indent, 0)

	for i, at := 0, 0; i < len(widths); i++ {
		if i < len(least) {
			widths[i] = max(widths[i], least[i])
		}

		widths[i] = min(widths[i], max(room-at, 0))
		at += widths[i] + len(fitGap)
	}

	lines := make([]string, len(rows))

	for i, row := range rows {
		cut := make([]Cell, len(row))
		for j, cell := range row {
			cut[j] = Cell{Text: ansi.Truncate(cell.Text, widths[j], "…"), Tone: cell.Tone}
		}

		if i == 0 {
			cut = fainted(cut)
		}

		lines[i] = c.tableLine(cut, widths, fitGap)
	}

	return c.ruled(lines)
}
