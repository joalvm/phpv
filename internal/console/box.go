package console

import "io"

// Terminal is what a box needs to run on the terminal of the user.
type Terminal struct {
	// In gives the keys of the user.
	In io.Reader

	// Out takes what the box draws: stderr, where the questions go.
	Out io.Writer

	// Color says whether Out shows the colors of the tones.
	Color bool
}

// Box gives room to a box in the terminal, below an empty line, and runs draw
// on the terminal of the user. draw reports whether the box left lines on the
// screen, as one that took an answer does, or went away, as one that the user
// left. After the first the next block starts after an empty line, as after
// any other block, and after the second it starts under the one that the box
// had above it. A box that ends in an error leaves nothing either. A box that
// opens where another one went away takes the empty line of that one.
//
// Box asks only where Interactive is true: the command checks it first, since
// a box that no one sees is one that no one can answer.
func (c *Console) Box(draw func(Terminal) (kept bool, err error)) error {
	if c.stderr.last != blockGap {
		if err := c.write("\n"); err != nil {
			return err
		}
	}

	kept, err := draw(Terminal{In: c.opts.Stdin, Out: c.opts.Stderr, Color: c.opts.StderrColor})

	next := blockGap
	if kept && err == nil {
		next = blockNone
	}

	c.stdout.last, c.stderr.last = next, next

	return err
}
