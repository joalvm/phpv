package console

import (
	"slices"
	"strings"
)

// Closing returns the lines of the blocks that the console printed after the
// last row of a step, those of stdout and those of stderr in the order that
// they came out, without the line of progress and with no empty line before
// the first one or after the last. A console that printed no row gives every
// block, and one with --json gives none. The full screen shows them when a
// change ends: its result, its warnings and its errors.
func (c *Console) Closing() []string {
	if c.opts.JSON {
		return nil
	}

	lines := c.closing
	if len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}

	return slices.Clone(lines)
}

// HasOutcome reports whether Closing holds a DONE or a WARNING block: the run
// has something to tell before the error that ended it, if one did.
func (c *Console) HasOutcome() bool {
	return c.outcome
}

// keep notes a printed block for Closing. A row of a step, which is a leader
// line or one that goes on the block of them, starts the closing over.
func (c *Console) keep(kind blockKind, block string) {
	if kind == blockLeader {
		c.closing, c.outcome = nil, false

		return
	}

	c.closing = append(c.closing, strings.Split(strings.TrimSuffix(block, "\n"), "\n")...)
}
