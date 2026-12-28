package window

import (
	"bytes"
	"io"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// Look is how a window draws: in which language, with color or without, and how
// wide its terminal is, with what the errors of its changes read as.
type Look struct {
	// Translator gives every text in the user's language.
	Translator *i18n.Translator

	// Color paints the tones. Without it the marks stay.
	Color bool

	// Columns is the width of the terminal.
	Columns int

	// Errors maps an error to the message and the hint that the command line
	// prints for it.
	Errors console.Table

	// Backups prints where the replaced php.ini files of names are, after what
	// was done, or is nil for nothing.
	Backups func(out *console.Console, names []string) error
}

// Text returns the text of key in the user's language.
func (l Look) Text(key string, args ...any) string {
	return l.Translator.Text(key, args...)
}

// Paint returns text in tone when the window has color.
func (l Look) Paint(tone console.Tone, text string) string {
	if !l.Color {
		return text
	}

	return console.Paint(tone, text)
}

// Console returns a console as wide as the terminal that writes on out.
func (l Look) Console(out io.Writer) *console.Console {
	width := func() int { return l.Columns }

	return console.New(console.Options{
		Stdout:      out,
		Stderr:      io.Discard,
		Translator:  l.Translator,
		Color:       l.Color,
		StderrColor: l.Color,
		Width:       width,
		StderrWidth: width,
	})
}

// Printed returns the lines that print writes on a console as wide as the
// terminal, as its last block printed them.
func (l Look) Printed(print func(c *console.Console) error) []string {
	var out bytes.Buffer

	if err := print(l.Console(&out)); err != nil {
		return nil
	}

	return strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
}

// WithoutBlankTop returns lines without the empty line that a block of a
// command starts with.
func WithoutBlankTop(lines []string) []string {
	if len(lines) > 0 && lines[0] == "" {
		return lines[1:]
	}

	return lines
}

// Fitted returns lines wrapped to width, so a line of a narrow terminal goes on
// in the next one, under its first letter, and loses nothing.
func (l Look) Fitted(lines []string, width int) []string {
	var fitted []string

	for _, line := range lines {
		text := strings.TrimLeft(line, " ")
		margin := line[:len(line)-len(text)]

		for part := range strings.SplitSeq(ansi.Wrap(text, max(width-len(margin), 1), " "), "\n") {
			fitted = append(fitted, strings.TrimRight(margin+part, " "))
		}
	}

	return fitted
}

// Words returns the words of the list of key that one key types: the letters.
func (l Look) Words(listKey string) []string {
	var letters []string

	for word := range strings.SplitSeq(l.Text(listKey), ",") {
		if word = strings.TrimSpace(word); ansi.StringWidth(word) == 1 {
			letters = append(letters, word)
		}
	}

	return letters
}

// isAnswer reports whether name, the name of a key, is one of the letters of
// the list of key, in any case.
func (l Look) isAnswer(listKey, name string) bool {
	return slices.ContainsFunc(l.Words(listKey), func(word string) bool {
		return strings.EqualFold(word, name)
	})
}
