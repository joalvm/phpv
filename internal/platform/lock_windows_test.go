package platform

import (
	"path/filepath"
	"testing"
)

func TestUnlockFile_WithoutALockIsAnError(t *testing.T) {
	t.Parallel()

	// UnlockFileEx refuses a range that the handle does not hold, so a
	// FileLock must never unlock twice through the system.
	file := openLockFile(t, filepath.Join(t.TempDir(), ".lock"))

	if err := unlockFile(file); err == nil {
		t.Errorf("unlockFile on a file with no lock error = nil, want an error")
	}
}
