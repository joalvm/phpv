package home

import "github.com/joalvm/phpv/internal/platform"

// Rename renames oldpath to newpath as platform.Rename does, but tries
// again a rename that Windows refuses as busy for the busy wait of this
// Home. The launcher copy of composer and the php.ini renames of phpini
// rename through it, so a test that holds one of those files gives the
// Home a wait of milliseconds and no run waits two seconds. A newpath that
// is read-only is a *ReadOnlyError, with no wait: it is no busy file.
func (h Home) Rename(oldpath, newpath string) error {
	if IsReadOnly(newpath) {
		return &ReadOnlyError{Path: newpath}
	}

	return platform.RenameWithin(oldpath, newpath, h.busyWait)
}
