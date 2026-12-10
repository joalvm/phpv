package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// holdWithoutDeleteSharing opens path as an antivirus that scans it does:
// other handles may read and write it, but not rename or delete it. It
// returns a func that closes the handle.
func holdWithoutDeleteSharing(t *testing.T, path string) func() {
	t.Helper()

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}

	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("open %s without delete sharing: %v", path, err)
	}

	closed := false

	release := func() {
		if !closed {
			closed = true

			if err := windows.CloseHandle(handle); err != nil {
				t.Errorf("close %s: %v", path, err)
			}
		}
	}

	t.Cleanup(release)

	return release
}

// newBuild writes a folder that holds php.exe and returns the folder and
// the path of php.exe.
func newBuild(t *testing.T) (string, string) {
	t.Helper()

	dir := filepath.Join(t.TempDir(), ".tmp-8.5")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	exe := filepath.Join(dir, "php.exe")
	if err := os.WriteFile(exe, []byte("a fake php.exe"), 0o600); err != nil {
		t.Fatal(err)
	}

	return dir, exe
}

func TestRenameWithin_WaitsForAHeldFileToBeReleased(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// pick returns the path to rename, of a build whose php.exe is exe.
		pick func(dir, exe string) string
	}{
		{name: "held_file", pick: func(_, exe string) string { return exe }},
		{name: "folder_with_a_held_file", pick: func(dir, _ string) string { return dir }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir, exe := newBuild(t)
			release := holdWithoutDeleteSharing(t, exe)
			from := tc.pick(dir, exe)
			to := from + "-renamed"

			if err := os.Rename(from, to); err == nil {
				t.Fatalf("os.Rename(%s) while php.exe is held succeeded, want Windows to refuse it", from)
			}

			time.AfterFunc(50*time.Millisecond, release)

			// The wait only ends the test if the handle is never closed.
			if err := renameWithin(from, to, 10*time.Second); err != nil {
				t.Fatalf("renameWithin(%s) while the handle closes error = %v", from, err)
			}

			if _, err := os.Stat(to); err != nil {
				t.Errorf("stat %s after the rename: %v", to, err)
			}
		})
	}
}

func TestRenameWithin_FailsWhenTheFileStaysHeld(t *testing.T) {
	t.Parallel()

	_, exe := newBuild(t)
	holdWithoutDeleteSharing(t, exe)

	err := renameWithin(exe, exe+"-renamed", 50*time.Millisecond)
	if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Errorf("renameWithin(%s) while held error = %v, want a sharing violation or access denied", exe, err)
	}

	if _, err := os.Stat(exe); err != nil {
		t.Errorf("stat %s after the refused rename: %v, want it in place", exe, err)
	}
}

func TestRenameWithin_DoesNotWaitOnAnotherError(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing")
	start := time.Now()

	err := renameWithin(missing, missing+"-renamed", 10*time.Second)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("renameWithin of a missing file error = %v, want one that matches fs.ErrNotExist", err)
	}

	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("renameWithin of a missing file took %v, want no wait", elapsed)
	}
}

func TestRename_RenamesAFreeFile(t *testing.T) {
	t.Parallel()

	_, exe := newBuild(t)

	if err := Rename(exe, exe+"-renamed"); err != nil {
		t.Fatalf("Rename(%s) error = %v", exe, err)
	}

	if _, err := os.Stat(exe + "-renamed"); err != nil {
		t.Errorf("stat the renamed file: %v", err)
	}
}
