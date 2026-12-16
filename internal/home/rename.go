package home

import "github.com/joalvm/phpv/internal/platform"

// Rename renames oldpath to newpath as os.Rename does, but tries again a
// rename that Windows refuses as busy, as while an antivirus scans a new
// php.exe, for the busy wait of this Home. Every rename inside the phpv
// folder goes through it, those of the Home itself and those of the
// features, so a test that holds a file or a folder gives the Home a wait
// of milliseconds and no run waits two seconds. A newpath that is
// read-only is a *ReadOnlyError, with no wait: it is no busy file.
func (h Home) Rename(oldpath, newpath string) error {
	if IsReadOnly(newpath) {
		return &ReadOnlyError{Path: newpath}
	}

	return platform.RenameWithin(oldpath, newpath, h.busyWait)
}

// RemoveAll removes path and what it holds, and tries again a removal that
// Windows refuses as busy for the busy wait of this Home, as Rename does.
func (h Home) RemoveAll(path string) error {
	return platform.RemoveAllWithin(path, h.busyWait)
}
