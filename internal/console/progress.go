package console

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Progress shows text as the one line of progress on stderr, over the line
// it shows already: a carriage return, the text, and a space for each
// character by which the old line was longer. It writes no line break and
// no escape sequence, so it shows with no color too. It does nothing
// unless stderr is a terminal, and with --json, so a log holds only whole
// lines.
//
// While a line shows, every other output of the console erases it before
// its first byte. A console is used by one goroutine at a time, as the
// commands that print are.
func (c *Console) Progress(text string) {
	if !c.opts.StderrIsTerminal || c.opts.JSON {
		return
	}

	// A character is a rune: the texts of phpv hold no wide character.
	width := utf8.RuneCountInString(text)
	_, _ = fmt.Fprint(c.opts.Stderr, "\r"+text+strings.Repeat(" ", max(0, c.progressWidth-width)))

	c.progressWidth = width
}

// ClearProgress erases the line of progress, leaving the cursor at the
// start of its row. With no line showing it writes nothing.
func (c *Console) ClearProgress() {
	if c.progressWidth == 0 {
		return
	}

	_, _ = fmt.Fprint(c.opts.Stderr, "\r"+strings.Repeat(" ", c.progressWidth)+"\r")

	c.progressWidth = 0
}
