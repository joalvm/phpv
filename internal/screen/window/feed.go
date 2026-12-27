package window

import (
	"sync"

	"github.com/joalvm/phpv/internal/download"
)

// Feed carries the progress of the downloads that the services report to the
// change that a window runs, so its row shows the bar. The services are built
// before the window, with Report as their progress, and the window attaches
// each change to the feed while it runs.
type Feed struct {
	mu     sync.Mutex
	change *Change
}

// Report tells the change that runs how far a download is. Nobody listens while
// no change runs, and a nil Feed hears nothing.
func (f *Feed) Report(progress download.Progress) {
	if running := f.attached(); running != nil {
		running.report(progress)
	}
}

// Attached reports whether a change hears the progress.
func (f *Feed) Attached() bool {
	return f.attached() != nil
}

// attached returns the change that hears the progress, or nil.
func (f *Feed) attached() *Change {
	if f == nil {
		return nil
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	return f.change
}

// attach makes c the change that hears the progress. A nil Feed has none.
func (f *Feed) attach(c *Change) {
	if f == nil {
		return
	}

	f.mu.Lock()
	f.change = c
	f.mu.Unlock()
}

// detach makes the feed hear no change, if c is the one that it hears.
func (f *Feed) detach(c *Change) {
	if f == nil {
		return
	}

	f.mu.Lock()
	if f.change == c {
		f.change = nil
	}
	f.mu.Unlock()
}
