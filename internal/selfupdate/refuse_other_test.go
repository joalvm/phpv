//go:build !windows

package selfupdate

import (
	"os"
	"testing"
)

// refuseNewFiles makes the folder at dir refuse a new file, as a folder
// that the user cannot write does. The root user writes in any folder, so a
// test run by it is skipped.
func refuseNewFiles(t *testing.T, dir string) {
	t.Helper()

	if os.Geteuid() == 0 {
		t.Skip("root creates a file in any folder")
	}

	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatalf("make %s read-only: %v", dir, err)
	}

	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Errorf("make %s writable again: %v", dir, err)
		}
	})
}
