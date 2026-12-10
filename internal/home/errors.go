package home

import (
	"errors"
	"fmt"
)

// ErrNoRoot reports an environment where neither PHPV_HOME nor LOCALAPPDATA
// is set, so phpv has no folder to keep its files in.
var ErrNoRoot = errors.New("neither PHPV_HOME nor LOCALAPPDATA is set")

// ErrEmptyVersion reports an empty minor version.
var ErrEmptyVersion = errors.New("the minor version is empty")

// VersionError reports a value that is not a minor version, like 8.5.
type VersionError struct {
	Value string
}

// Error names the value.
func (e *VersionError) Error() string {
	return fmt.Sprintf("%q is not a minor version, like 8.5", e.Value)
}

// LockedError reports that another writer held the lock of the Home until
// the wait for it ended. It matches the error of the context that ended
// the wait through errors.Is: context.DeadlineExceeded when the lock wait
// of Options ran out.
type LockedError struct {
	// Path is the lock file.
	Path string
	// Err is the error of the context that ended the wait.
	Err error
}

// Error names the lock and why the wait ended.
func (e *LockedError) Error() string {
	return fmt.Sprintf("another writer holds the lock %s: %v", e.Path, e.Err)
}

// Unwrap returns the error of the context.
func (e *LockedError) Unwrap() error {
	return e.Err
}
