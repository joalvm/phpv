//go:build !windows

package platform

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestVerifySignature_IsUnsupportedOutsideWindows(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "vc_redist.x64.exe")

	if err := VerifySignature(path, "Microsoft Corporation"); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("VerifySignature(%q) = %v, want an error that matches errors.ErrUnsupported", path, err)
	}
}
