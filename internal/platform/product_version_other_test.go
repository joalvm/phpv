//go:build !windows

package platform

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestReadProductVersion_IsUnsupportedOutsideWindows(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "php.exe")
	platformtest.WritePE(t, path, platformtest.PE{LinkerMajor: 14, LinkerMinor: 44})

	if got, err := ReadProductVersion(path); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("ReadProductVersion(%q) = %q, %v, want an error that matches errors.ErrUnsupported", path, got, err)
	}
}
