//go:build !windows

package platform

import (
	"errors"
	"testing"
)

func TestSystemDir_IsUnsupportedOutsideWindows(t *testing.T) {
	t.Parallel()

	if dir, err := SystemDir(); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("SystemDir() = %q, %v, want an error that matches errors.ErrUnsupported", dir, err)
	}
}
