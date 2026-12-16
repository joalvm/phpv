//go:build !windows

package platform

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestReadOriginalFilename_IsUnsupportedOutsideWindows(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "vc_redist.x64.exe")

	if got, err := ReadOriginalFilename(path); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("ReadOriginalFilename(%q) = %q, %v, want an error that matches errors.ErrUnsupported", path, got, err)
	}
}
