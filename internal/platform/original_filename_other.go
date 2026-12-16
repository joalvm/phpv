//go:build !windows

package platform

import (
	"errors"
	"fmt"
)

// ReadOriginalFilename returns an error that matches errors.ErrUnsupported:
// version resources are read only on Windows.
func ReadOriginalFilename(path string) (string, error) {
	return "", fmt.Errorf("read the original file name of %s: %w", path, errors.ErrUnsupported)
}
