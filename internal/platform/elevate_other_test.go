//go:build !windows

package platform

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestRunElevated_IsUnsupportedOutsideWindows(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "vc_redist.x64.exe")

	if code, err := RunElevated(path, []string{"/install"}); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("RunElevated(%q) = %d, %v, want an error that matches errors.ErrUnsupported", path, code, err)
	}
}
