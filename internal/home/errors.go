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

// TargetError reports a current junction whose target is not the folder of
// a minor version in versions, like a folder outside the phpv folder.
type TargetError struct {
	// Link is the path of current.
	Link string
	// Target is the folder that current points to.
	Target string
}

// Error names the link and its target.
func (e *TargetError) Error() string {
	return fmt.Sprintf("%s points to %s, which is not the folder of a phpv version", e.Link, e.Target)
}

// InUseError reports a version folder that Windows refused to set aside,
// as when a terminal has its current folder inside it.
type InUseError struct {
	// Path is the version folder.
	Path string
	// Err is the error of the refused rename.
	Err error
}

// Error names the folder.
func (e *InUseError) Error() string {
	return fmt.Sprintf("%s is in use: %v", e.Path, e.Err)
}

// Unwrap returns the error of the refused rename.
func (e *InUseError) Unwrap() error {
	return e.Err
}
