package picker

import (
	"strings"

	"github.com/joalvm/phpv/internal/console"
)

// Frame returns the lines of a box of width columns, drawn as the boxes that
// choose are: the title in its top line, each of lines between two vertical
// lines, and the text of bottom in its bottom line, when it has one. A line
// that is wider than the box is cut with …, and the lines of the frame are in
// the accent tone when color is on. A line may hold color of its own.
func Frame(color bool, width int, title string, lines []string, bottom string) []string {
	ink := painter{color: color, lines: console.ToneAccent}
	inner := Inside(width)

	framed := []string{topLine(ink, width, title)}

	for _, line := range lines {
		cut := fit(line, inner)

		framed = append(framed, frame(ink, "", cut+strings.Repeat(" ", inner-console.Width(cut))))
	}

	return append(framed, bottomLine(ink, width, bottom))
}

// topLine returns the line of a box of width columns that holds its question,
// or the line with no question when it is empty.
func topLine(ink painter, width int, question string) string {
	if question == "" {
		return " " + ink.line("┌"+strings.Repeat("─", max(width-3, 0))+"┐")
	}

	question = fit(question, width-6)
	dashes := strings.Repeat("─", max(width-5-console.Width(question), 0))

	return " " + ink.line("┌") + " " + question + " " + ink.line(dashes+"┐")
}

// bottomLine returns the line of a box of width columns that holds the text of
// its state, or the line with no text when it is empty.
func bottomLine(ink painter, width int, text string) string {
	text = fit(text, width-8)
	if text == "" {
		return " " + ink.line("└"+strings.Repeat("─", max(width-3, 0))+"┘")
	}

	dashes := strings.Repeat("─", max(width-7-console.Width(text), 0))

	return " " + ink.line("└"+dashes) + " " + ink.faint(text) + " " + ink.line("──┘")
}

// Inside returns how many columns a line has inside a frame of width columns.
func Inside(width int) int { return max(width-edges, 0) }
