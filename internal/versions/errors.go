package versions

import (
	"errors"
	"fmt"
)

// errNoActiveVersion reports that current points at no installed version:
// it is missing, it is no link, or its target is no installed version.
var errNoActiveVersion = errors.New("no version is active")

// notInstalledError reports a minor version that has no folder in
// versions.
type notInstalledError struct {
	minor string
}

// Error names the version.
func (e *notInstalledError) Error() string {
	return "PHP " + e.minor + " is not installed"
}

// downloadError reports what phpv could not download, the index of the
// PHP builds or a build, with the error of the download.
type downloadError struct {
	url string
	err error
}

// Error names the URL and the cause.
func (e *downloadError) Error() string {
	return fmt.Sprintf("download %s: %v", e.url, e.err)
}

// Unwrap returns the error of the download.
func (e *downloadError) Unwrap() error {
	return e.err
}

// argumentsError reports a command given another number of arguments
// than it takes.
type argumentsError struct {
	command string
	want    int
	got     int
}

// Error names the command and both numbers.
func (e *argumentsError) Error() string {
	return fmt.Sprintf("%s takes %d arguments, got %d", e.command, e.want, e.got)
}
