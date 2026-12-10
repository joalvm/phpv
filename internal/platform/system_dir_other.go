//go:build !windows

package platform

import (
	"errors"
	"fmt"
)

// SystemDir returns an error that matches errors.ErrUnsupported: only
// Windows has a system folder with a VC++ runtime.
func SystemDir() (string, error) {
	return "", fmt.Errorf("find the Windows system folder: %w", errors.ErrUnsupported)
}
