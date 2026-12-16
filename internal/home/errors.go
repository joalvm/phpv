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
// the lock wait of Options ran out. It matches context.DeadlineExceeded
// through errors.Is.
type LockedError struct {
	// Path is the lock file.
	Path string
	// Err is the error of the wait that ran out.
	Err error
}

// Error names the lock and why the wait ended.
func (e *LockedError) Error() string {
	return fmt.Sprintf("another writer holds the lock %s: %v", e.Path, e.Err)
}

// Unwrap returns the error of the wait that ran out.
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

// StagingInUseError reports a staging folder that Windows refused to rename
// to the folder of its version, as while an antivirus checks the files that
// phpv just extracted into it.
type StagingInUseError struct {
	// Version is the minor version, like 8.5.
	Version string
	// Err is the error of the refused rename.
	Err error
}

// Error names the version.
func (e *StagingInUseError) Error() string {
	return fmt.Sprintf("the staging folder of %s is in use: %v", e.Version, e.Err)
}

// Unwrap returns the error of the refused rename.
func (e *StagingInUseError) Unwrap() error {
	return e.Err
}

// ReadOnlyError reports a file that phpv would replace and that is
// read-only. Windows refuses to replace it as access denied, which is also
// how it refuses a file that a program holds, so phpv checks the file first
// and does not wait for it.
type ReadOnlyError struct {
	// Path is the read-only file.
	Path string
}

// Error names the file.
func (e *ReadOnlyError) Error() string {
	return fmt.Sprintf("%s is read-only", e.Path)
}
