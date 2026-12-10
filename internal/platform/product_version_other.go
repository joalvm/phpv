//go:build !windows

package platform

import (
	"errors"
	"fmt"
)

// ReadProductVersion returns an error that matches errors.ErrUnsupported:
// version resources are read only on Windows.
func ReadProductVersion(path string) (string, error) {
	return "", fmt.Errorf("read the product version of %s: %w", path, errors.ErrUnsupported)
}
