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
