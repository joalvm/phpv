package console

import (
	"fmt"
	"strings"
)

// progressCells is how many cells the bar of a download has.
const progressCells = 52

// eraseProgress goes up from the bar to the empty line above the block of
// progress, and erases from there to the end of the screen.
const eraseProgress = "\r\x1b[2A\x1b[J"

// Progress shows how far the download of the file name is, as a block on
// stderr: an empty line, the name, and the bar, which each call draws over the
// one that shows already. received is the bytes that arrived, and total the
// size of the file, or a number that is not positive when the server gave
// none, which shows the megabytes with no bar. Without color, the bar is the
// whole block, since only an escape sequence can erase more than its own line.
// It does nothing unless stderr is a terminal, and with --json, so a log holds
// only whole lines.
//
// While the block shows, every other output of the console erases it before
// its first byte. A console is used by one goroutine at a time, as the
// commands that print are.
func (c *Console) Progress(name string, received, total int64) {
	if !c.opts.StderrIsTerminal || c.opts.JSON {
		return
	}

	opening := ""
	if c.progressWidth == 0 && c.stderr.color {
		opening = "\n" + strings.Repeat(" ", indent) + c.opts.Translator.Text("console.progress_name", name) + "\n"
	}

	line := c.progressLine(received, total)

	// A column is a character: the texts of phpv hold no wide character.
	width := len(line.runes)
	_, _ = fmt.Fprint(c.opts.Stderr, opening+"\r"+line.paintOn(&c.stderr)+strings.Repeat(" ", max(0, c.progressWidth-width)))

	c.progressWidth = width
}

// progressLine returns the line of progress of a download: the bar with its
// full cells in the accent tone and its empty cells dim, the percentage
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
		joined(literal(strings.Repeat("░", progressCells-full), ToneRule)).
		joined(literal("  "+texts.Text("console.percentage", percent)+"  ", TonePlain)).
		joined(literal(size, ToneFaint))
}

// ClearProgress erases the block of progress and leaves the cursor where it
// was before the block. With no block showing it writes nothing.
func (c *Console) ClearProgress() {
	if c.progressWidth == 0 {
		return
	}

	erase := eraseProgress
	if !c.stderr.color {
		erase = "\r" + strings.Repeat(" ", c.progressWidth) + "\r"
	}

	_, _ = fmt.Fprint(c.opts.Stderr, erase)

	c.progressWidth = 0
}
