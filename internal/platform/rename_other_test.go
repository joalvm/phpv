//go:build !windows

package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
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

func TestRenameWithin_RenamesAFileWhateverTheWait(t *testing.T) {
	t.Parallel()

	for _, wait := range []time.Duration{0, time.Hour} {
		path := filepath.Join(t.TempDir(), "php.ini")
		if err := os.WriteFile(path, []byte("[PHP]\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		if err := RenameWithin(path, path+"-renamed", wait); err != nil {
			t.Fatalf("RenameWithin(%s, %v) error = %v", path, wait, err)
		}

		if _, err := os.Stat(path + "-renamed"); err != nil {
			t.Errorf("stat the renamed file after a wait of %v: %v", wait, err)
		}
	}
}

func TestIsBusy_IsNeverTrueWhereNoRenameIsRefusedAsBusy(t *testing.T) {
	t.Parallel()

	for _, err := range []error{nil, fs.ErrPermission, os.ErrPermission, errors.New("a sharing violation")} {
		if IsBusy(err) {
			t.Errorf("IsBusy(%v) = true, want false", err)
		}
	}
}
