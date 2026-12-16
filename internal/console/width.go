package console

import "github.com/charmbracelet/x/ansi"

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
