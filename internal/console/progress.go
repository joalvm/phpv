package console

import (
	"fmt"
	"strings"
)

// besideBar is how many columns the line of progress keeps for what is not its
// bar: the indent, the percentage and the longest size, " 100%  999.9 / 999.9 MB"
// with the spaces around it. The bar takes the rest of the line.
const besideBar = 27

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

	width := line.width()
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

	bar, percent := Bar(max(c.stderr.width()-besideBar, 0), received, total)
	texts := c.opts.Translator
	size := texts.Text("console.progress_size", c.decimal(float64(received)/bytesInMegabyte), c.Megabytes(total))

	return margin.
		joined(literal(bar[0].Text, bar[0].Tone)).
		joined(literal(bar[1].Text, bar[1].Tone)).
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

// Bar returns the two cells of a bar of width columns that shows how far
// received is of total: the full ones in the accent tone, then the empty ones
// as dim as a rule, and the percentage, rounded down, so 100 shows only when
// every byte arrived. A cell is full from half of it, and the last one only
// when every byte arrived, so a bar never looks done before it is. A total
// that is not positive has nothing to measure: the bar is empty and the
// percentage 0. The line of progress of a download and the row of a version
// being installed in the full screen draw the same bar.
func Bar(width int, received, total int64) (bar []Cell, percent int) {
	width = max(width, 0)

	if total > 0 {
		percent = int(min(100, max(received, 0)*100/total))
	}

	full := (width*percent + 50) / 100
	if percent < 100 {
		full = min(full, max(width-1, 0))
	}

	return []Cell{
		{Text: strings.Repeat("█", full), Tone: ToneAccent},
		{Text: strings.Repeat("░", width-full), Tone: ToneRule},
	}, percent
}
