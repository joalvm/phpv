package screen

import "charm.land/lipgloss/v2"

// tone is how a word of the grid is painted: the tones of the text
// matrices of phpv ext list.
type tone int

const (
	toneNone tone = iota
	toneStrong
	toneGood
	toneBad
	toneWarning
	toneFaint
)

// painter paints the words of the grid in their tone. Without color it
// returns every word as it is, so the screen keeps each word and mark.
type painter struct {
	color bool
}

// paint returns text in the tone t, or text itself when the painter has no
// color or t has no tone.
func (p painter) paint(text string, t tone) string {
	if !p.color || t == toneNone || text == "" {
		return text
	}

	return styleOf(t).Render(text)
}

// styleOf returns the style of the tone t: bold, green, red, yellow or
// dim.
func styleOf(t tone) lipgloss.Style {
	style := lipgloss.NewStyle()

	switch t {
	case toneStrong:
		return style.Bold(true)
	case toneGood:
		return style.Foreground(lipgloss.Green)
	case toneBad:
		return style.Foreground(lipgloss.Red)
	case toneWarning:
		return style.Foreground(lipgloss.Yellow)
	case toneFaint:
		return style.Faint(true)
	case toneNone:
	}

	return style
}
