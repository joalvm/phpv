//go:build !windows

package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRename_RenamesAFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "php.ini")
	if err := os.WriteFile(path, []byte("[PHP]\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Rename(path, path+"-renamed"); err != nil {
		t.Fatalf("Rename(%s) error = %v", path, err)
	}

	if _, err := os.Stat(path + "-renamed"); err != nil {
		t.Errorf("stat the renamed file: %v", err)
	}
}
