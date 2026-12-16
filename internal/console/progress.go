package console

import (
	"fmt"
	"strings"
)

// progressCells is how many cells the bar of a download has.
const progressCells = 52

// Progress shows how far a download is as the one line of progress on stderr,
// over the line it shows already: a carriage return, the bar, and a space for
// each column by which the old line was wider. received is the bytes that
// arrived, and total the size of the file, or a number that is not positive
// when the server gave none, which shows the megabytes with no bar. It writes
// no line break, and no escape sequence without color. It does nothing unless
// stderr is a terminal, and with --json, so a log holds only whole lines.
//
// While a line shows, every other output of the console erases it before its
// first byte. A console is used by one goroutine at a time, as the commands
// that print are.
func (c *Console) Progress(received, total int64) {
	if !c.opts.StderrIsTerminal || c.opts.JSON {
		return
	}

	line := c.progressLine(received, total)

	// A column is a character: the texts of phpv hold no wide character.
	width := len(line.runes)
	_, _ = fmt.Fprint(c.opts.Stderr, "\r"+line.paintOn(&c.stderr)+strings.Repeat(" ", max(0, c.progressWidth-width)))

	c.progressWidth = width
}

// progressLine returns the line of progress of a download: the bar with its
// full cells in the accent tone and its empty cells faint, the percentage
// rounded down, and the megabytes that arrived and the size, faint.
func (c *Console) progressLine(received, total int64) styledText {
	margin := literal(strings.Repeat(" ", indent), TonePlain)

	if total <= 0 {
		return margin.joined(literal(c.Megabytes(received), ToneFaint))
	}

	// The percentage rounds down, so 100 shows only when every byte arrived.
	percent := int(min(100, received*100/total))
	full := progressCells * percent / 100
	texts := c.opts.Translator
	size := texts.Text("console.progress_size", c.decimal(float64(received)/bytesInMegabyte), c.Megabytes(total))

	return margin.
		joined(literal(strings.Repeat("█", full), ToneAccent)).
		joined(literal(strings.Repeat("░", progressCells-full), ToneFaint)).
		joined(literal("  "+texts.Text("console.percentage", percent)+"  ", TonePlain)).
		joined(literal(size, ToneFaint))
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
