package window

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
)

// boxEdges is how many columns the lines of a box take in a row, with the
// spaces beside them: " │ " before the text and " │" after it.
const boxEdges = 5

// Box returns the lines of a box of width columns: the title in its top line,
// each of lines between two vertical lines, and the text of bottom in its
// bottom line, when it has one. A line that is wider than the box is cut with
// …, and the lines of the box are in the accent tone when color is on. A line
// may hold color of its own.
func Box(color bool, width int, title string, lines []string, bottom string) []string {
	ink := Look{Color: color}
	side := ink.Paint(console.ToneAccent, "│")
	inner := Inside(width)

	boxed := []string{boxTop(ink, width, title)}

	for _, line := range lines {
		cut := boxCut(line, inner)

		boxed = append(boxed, " "+side+" "+cut+strings.Repeat(" ", inner-console.Width(cut))+" "+side)
	}

	return append(boxed, boxBottom(ink, width, bottom))
}

// Inside returns how many columns a line has inside a box of width columns.
func Inside(width int) int { return max(width-boxEdges, 0) }

// boxTop returns the line of a box of width columns that holds its title, or
// the line with no title when it is empty.
func boxTop(ink Look, width int, title string) string {
	line := func(text string) string { return ink.Paint(console.ToneAccent, text) }

	if title == "" {
		return " " + line("┌"+strings.Repeat("─", max(width-3, 0))+"┐")
	}

	title = boxCut(title, width-6)
	dashes := strings.Repeat("─", max(width-5-console.Width(title), 0))

	return " " + line("┌") + " " + title + " " + line(dashes+"┐")
}

// boxBottom returns the line of a box of width columns that holds the text of
// its state, or the line with no text when it is empty.
func boxBottom(ink Look, width int, text string) string {
	line := func(piece string) string { return ink.Paint(console.ToneAccent, piece) }

	text = boxCut(text, width-8)
	if text == "" {
		return " " + line("└"+strings.Repeat("─", max(width-3, 0))+"┘")
	}

	dashes := strings.Repeat("─", max(width-7-console.Width(text), 0))

	return " " + line("└"+dashes) + " " + ink.Paint(console.ToneFaint, text) + " " + line("──┘")
}

// boxCut returns text cut to width columns, with … as the last one when it
// had to cut.
func boxCut(text string, width int) string {
	return ansi.Truncate(text, max(0, width), "…")
}
