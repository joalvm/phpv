package matrix

import "github.com/joalvm/phpv/internal/console"

// painter paints the words of the grid in their tone, the ones that the text
// matrices of phpv ext list have. Without color it returns every word as it is,
// so the screen keeps each word and mark.
type painter struct {
	color bool
}

// paint returns text in the tone t, or text itself when the painter has no
// color.
func (p painter) paint(text string, t console.Tone) string {
	if !p.color {
		return text
	}

	return console.Paint(t, text)
}
