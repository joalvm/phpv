package home

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestHome_RenameMovesAFreeFileAndNamesAMissingOne(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	from := filepath.Join(dir, "composer.exe")
	writeTestFile(t, from, "old")

	h := New(dir, Options{})

	if err := h.Rename(from, from+"-renamed"); err != nil {
		t.Fatalf("Rename(%q) error = %v", from, err)
	}

	assertContent(t, from+"-renamed", "old")

	if _, err := os.Stat(from); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat %q after the rename = %v, want no file", from, err)
	}

	if err := h.Rename(from, from+"-again"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Rename(%q) of a missing file error = %v, want one that matches fs.ErrNotExist", from, err)
	}
}
