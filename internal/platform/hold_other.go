//go:build !windows

package platform

import (
	"errors"
	"fmt"
	"io"
)

// HoldFile returns an error that matches errors.ErrUnsupported: only
// Windows lets a program keep a file from being changed while it runs.
func HoldFile(path string) (io.Closer, error) {
	return nil, fmt.Errorf("hold %s: %w", path, errors.ErrUnsupported)
}
