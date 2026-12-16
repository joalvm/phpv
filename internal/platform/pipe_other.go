//go:build !windows

package platform

import (
	"errors"
	"syscall"
)

// isUnread reports whether err is how the system refuses a write to a pipe
// that nobody reads.
func isUnread(err error) bool {
	return errors.Is(err, syscall.EPIPE)
}
