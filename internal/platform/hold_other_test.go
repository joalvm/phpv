//go:build !windows

package platform

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestHoldFile_IsUnsupportedOutsideWindows(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "vc_redist.x64.exe")

	if held, err := HoldFile(path); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("HoldFile(%q) = %v, %v, want an error that matches errors.ErrUnsupported", path, held, err)
	}
}
