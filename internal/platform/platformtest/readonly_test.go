package platformtest

import (
	"os"
	"path/filepath"
	"testing"
)

// writeBit reports whether the mode of the file at path has the write bit
// of its owner, which on Windows is the lack of the read-only attribute.
func writeBit(t *testing.T, path string) bool {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	return info.Mode().Perm()&0o200 != 0
}

func TestReadOnly_TakesTheWriteBitUntilTheTestEnds(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "php.ini")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("read_only", func(t *testing.T) {
		ReadOnly(t, path)

		if writeBit(t, path) {
			t.Errorf("%s after ReadOnly has its write bit, want it read-only", path)
		}
	})

	if !writeBit(t, path) {
		t.Errorf("%s after the test that made it read-only ended is still read-only, want its write bit back", path)
	}
}
