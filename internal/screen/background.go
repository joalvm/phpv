package screen

import "context"

// background is what a tab whose data is read in the background keeps of
// that read.
type background struct {
	// read numbers the reads, so the result of one that was left behind is
	// not taken for the one that runs.
	read int

	// started is true once a read has started, and reading while one runs.
	started, reading bool

	// stale is true when something changed what the tab shows after the last
	// read started.
	stale bool

	// cancel ends the read that runs.
	cancel context.CancelFunc
}

// due reports whether the tab has to read: it has not, or something changed
// since it did, and no read runs.
func (b background) due() bool {
	return !b.reading && (!b.started || b.stale)
}

// begin starts another read, which ends with parent, and returns its context.
func (b *background) begin(parent context.Context) context.Context {
	ctx, cancel := context.WithCancel(parent)

	b.read++
	b.started, b.reading, b.stale = true, true, false
	b.cancel = cancel

	return ctx
}

// ends reports whether read is the one that runs, and ends it when it is.
func (b *background) ends(read int) bool {
	if !b.reading || read != b.read {
		return false
	}

	b.cancel()
	b.cancel, b.reading = nil, false

	return true
}

// abandon drops the read that runs, if one does, and leaves the tab due for
// another.
func (b *background) abandon() {
	if b.cancel != nil {
		b.cancel()
		b.cancel = nil
	}

	b.reading = false
	b.stale = true
}
