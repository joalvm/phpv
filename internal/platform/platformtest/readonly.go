package platformtest

import (
	"os"
	"testing"
)

// ReadOnly makes the file at path read-only, as the attribute of Windows
// or the mode of other systems says, and gives it back its write bit when
// the test ends, so the temporary folder of the test can be removed.
func ReadOnly(tb testing.TB, path string) {
	tb.Helper()

	if err := os.Chmod(path, 0o444); err != nil {
		tb.Fatalf("make %s read-only: %v", path, err)
	}

	tb.Cleanup(func() {
		if err := os.Chmod(path, 0o644); err != nil {
			tb.Errorf("give %s its write bit back: %v", path, err)
		}
	})
}
