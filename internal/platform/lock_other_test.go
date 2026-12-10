//go:build !windows

package platform

import (
	"path/filepath"
	"testing"
)

func TestUnlockFile_WithoutALockSucceeds(t *testing.T) {
	t.Parallel()

	// flock unlocks a file that holds no lock without complaint, unlike
	// UnlockFileEx on Windows.
	file := openLockFile(t, filepath.Join(t.TempDir(), ".lock"))

	if err := unlockFile(file); err != nil {
		t.Errorf("unlockFile on a file with no lock error = %v, want nil", err)
	}
}
