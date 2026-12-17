package console

import "github.com/charmbracelet/x/ansi"

// fileWidth is how many columns a line fills where there is no terminal to ask:
// those of a terminal of 80.
const fileWidth = 79

// LineWidth returns how many columns a line fills in a terminal of columns:
// every one but the last, since a terminal that is written in its last column
// may wrap. Where there is no terminal, which is 0, they are 79.
func LineWidth(columns int) int {
	if columns <= 0 {
		return fileWidth
	}

	return max(columns-1, 1)
}

// Width returns how many columns of a terminal text takes. A letter of most
// alphabets takes one, and an ideograph or an emoji takes two: a path of the
// user can hold them. A sequence of color takes none.
func Width(text string) int {
	return ansi.StringWidth(text)
}

// width returns how many columns the text takes.
func (t styledText) width() int {
	return Width(string(t.runes))
}
