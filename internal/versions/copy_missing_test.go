package versions

import (
	"path/filepath"
	"testing"
)

func TestCopyMissingFiles_ReportsAFolderItCannotWrite(t *testing.T) {
	t.Parallel()

	if err := copyMissingFiles(filepath.Join(t.TempDir(), "missing"), t.TempDir(), isDLL); err != nil {
		t.Errorf("copyMissingFiles of a missing folder = %v, want nil: nothing to keep", err)
	}

	old := t.TempDir()
	writeFile(t, filepath.Join(old, "php_xdebug.dll"), "xdebug")

	target := filepath.Join(t.TempDir(), "file")
	writeFile(t, target, "a file where the new folder should be")

	if err := copyMissingFiles(old, target, isDLL); err == nil {
		t.Errorf("copyMissingFiles into a file = nil, want an error")
	}
}
