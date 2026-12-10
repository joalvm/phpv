//go:build !windows

package platform

import (
	"errors"
	"fmt"
)

// RunElevated returns an error that matches errors.ErrUnsupported: only
// Windows runs a program as administrator through the UAC prompt.
func RunElevated(path string, _ []string) (int, error) {
	return 0, fmt.Errorf("run %s as administrator: %w", path, errors.ErrUnsupported)
}
