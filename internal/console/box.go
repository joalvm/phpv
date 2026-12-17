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
	if err := c.openBelow(""); err != nil {
		return err
	}

	kept, err := draw(Terminal{In: c.opts.Stdin, Out: c.opts.Stderr, Color: c.opts.StderrColor})

	c.stdout.last, c.stderr.last = blockNone, blockNone

	if !kept || err != nil {
		c.leaveGap()
	}

	return err
}

// openBelow writes text on stderr below an empty line, or below the one that
// a box that went away left.
func (c *Console) openBelow(text string) error {
	if c.stderr.last != blockGap {
		text = "\n" + text
	}

	c.takeGap(&c.stderr)

	return c.write(text)
}

// leaveGap notes the empty line that a box that went away left above it, for
// the first block on the screen, whatever its stream.
func (c *Console) leaveGap() {
	c.stderr.last = blockGap

	if c.oneScreen() {
		c.stdout.last = blockGap
	}
}

// takeGap notes that s prints below the empty line that a box left, if there
// is one, so the block that follows needs its own.
func (c *Console) takeGap(s *stream) {
	if s == &c.stdout && !c.oneScreen() {
		return
	}

	for _, stream := range []*stream{&c.stdout, &c.stderr} {
		if stream.last == blockGap {
			stream.last = blockNone
		}
	}
}

// oneScreen reports whether stdout shows on the terminal, where the boxes of
// stderr are, and not in a file or in another program.
func (c *Console) oneScreen() bool {
	return c.stdout.terminal != nil && c.stdout.terminal() > 0
}
