package platform

import (
	"errors"

	"golang.org/x/sys/windows"
)

// isUnread reports whether err is how Windows refuses a write to a pipe that
// nobody reads: the pipe is closing, or it is closed.
func isUnread(err error) bool {
	return errors.Is(err, windows.ERROR_NO_DATA) || errors.Is(err, windows.ERROR_BROKEN_PIPE)
}
