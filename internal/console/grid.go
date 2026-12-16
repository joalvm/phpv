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
	// ToneAccent is cyan, for a command that a text tells to run.
	ToneAccent
	// ToneRule is dimmer than ToneFaint, for the dots and the lines that lead
	// the eye and say nothing.
	ToneRule
)

// Cell is one cell of a grid: its text and its tone.
type Cell struct {
	Text string
	Tone Tone
}

// columnGap separates two columns of a grid.
const columnGap = "  "

// tableGap separates two columns of a table. The first column of a table
// leaves room for a name of nameWidth columns, and the others for a word of
// cellWidth, so tables with short names look alike.
const (
	tableGap  = "   "
	nameWidth = 11
	cellWidth = 5
)

// sgrReset ends the sequence of a tone.
const sgrReset = "\x1b[0m"

// sgr returns the sequence that starts the display attributes codes, which
// are the numbers of SGR separated by semicolons.
func sgr(codes string) string {
	return "\x1b[" + codes + "m"
}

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
		lines[i] = c.gridLine(row, widths, columnGap)
	}

	return strings.Join(lines, "\n")
}

// tableLines returns rows as the lines of a table, in aligned columns.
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
		lines[i] = c.gridLine(row, widths, tableGap)
	}

	return lines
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

// gridLine returns row padded to widths, with gap between its cells, and
// painted when color is on. The last cell has no padding after it.
func (c *Console) gridLine(row []Cell, widths []int, gap string) string {
	var line strings.Builder

	for i, cell := range row {
		if i > 0 {
			line.WriteString(gap)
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
// plain cell. The tones are those of "Color" in the terminal spec: they
// use the 16 colors of the terminal, with the bright red, and dim the faint
// one for a rule.
func toneSequence(tone Tone) string {
	if codes := toneCodes(tone); codes != "" {
		return sgr(codes)
	}

	return ""
}

// toneCodes returns the SGR codes of tone, and none for a plain one.
func toneCodes(tone Tone) string {
	switch tone {
	case ToneStrong:
		return "1"
	case ToneGood:
		return "32"
	case ToneBad:
		return "91"
	case ToneWarning:
		return "33"
	case ToneFaint:
		return "90"
	case ToneAccent:
		return "36"
	case ToneRule:
		return "2;90"
	case TonePlain:
		return ""
	}

	return ""
}
