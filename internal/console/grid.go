package console

import (
	"strings"
	"unicode/utf8"
)

// Tone is how a cell of a grid looks when the console shows color.
type Tone int

// The tones of a cell. With color off, every tone looks like TonePlain.
const (
	// TonePlain is the color of the terminal.
	TonePlain Tone = iota
	// ToneStrong is bold, for a header.
	ToneStrong
	// ToneGood is green, for what is on or fine.
	ToneGood
	// ToneBad is red, for what is off or broken.
	ToneBad
	// ToneWarning is yellow, for what needs a look.
	ToneWarning
	// ToneFaint is dim, for what is not there.
	ToneFaint
)

// Cell is one cell of a grid: its text and its tone.
type Cell struct {
	Text string
	Tone Tone
}

// columnGap separates two columns of a grid.
const columnGap = "  "

// sgrReset ends the sequence of a tone.
const sgrReset = "\x1b[0m"

// Grid returns rows as text in aligned columns, one line per row, with no
// newline after the last one. The first row is the header, but the grid
// treats it as any other: its cells carry their own tones. Each column is
// as wide as its widest cell, counted in Unicode code points, and columns
// are separated by two spaces. No line ends in a space. With color on, a
// cell that is not plain sits inside the sequence of its tone, and the
// padding stays outside it, so the columns line up by what shows. A row
// may have fewer cells than another.
func (c *Console) Grid(rows [][]Cell) string {
	widths := columnWidths(rows)
	lines := make([]string, len(rows))

	for i, row := range rows {
		lines[i] = c.gridLine(row, widths)
	}

	return strings.Join(lines, "\n")
}

// columnWidths returns the width of each column of rows: the most code
// points that one of its cells holds.
func columnWidths(rows [][]Cell) []int {
	var widths []int

	for _, row := range rows {
		for i, cell := range row {
			if i == len(widths) {
				widths = append(widths, 0)
			}

			widths[i] = max(widths[i], utf8.RuneCountInString(cell.Text))
		}
	}

	return widths
}

// gridLine returns row padded to widths and painted when color is on. The
// last cell has no padding after it.
func (c *Console) gridLine(row []Cell, widths []int) string {
	var line strings.Builder

	for i, cell := range row {
		if i > 0 {
			line.WriteString(columnGap)
		}

		line.WriteString(c.paint(cell))

		if i < len(row)-1 {
			line.WriteString(strings.Repeat(" ", widths[i]-utf8.RuneCountInString(cell.Text)))
		}
	}

	return strings.TrimRight(line.String(), " ")
}

// paint returns the text of cell, inside the sequence of its tone when
// the color of the console is on and the cell has a tone and a text.
func (c *Console) paint(cell Cell) string {
	sequence := toneSequence(cell.Tone)
	if !c.opts.Color || sequence == "" || cell.Text == "" {
		return cell.Text
	}

	return sequence + cell.Text + sgrReset
}

// toneSequence returns the SGR sequence that starts tone, and none for a
// plain cell.
func toneSequence(tone Tone) string {
	switch tone {
	case ToneStrong:
		return "\x1b[1m"
	case ToneGood:
		return "\x1b[32m"
	case ToneBad:
		return "\x1b[31m"
	case ToneWarning:
		return "\x1b[33m"
	case ToneFaint:
		return "\x1b[2m"
	case TonePlain:
		return ""
	}

	return ""
}
