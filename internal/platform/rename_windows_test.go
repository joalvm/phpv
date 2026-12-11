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
			if err := RenameWithin(from, to, 10*time.Second); err != nil {
				t.Fatalf("RenameWithin(%s) while the handle closes error = %v", from, err)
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

	err := RenameWithin(exe, exe+"-renamed", 50*time.Millisecond)
	if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Errorf("RenameWithin(%s) while held error = %v, want a sharing violation or access denied", exe, err)
	}

	if _, err := os.Stat(exe); err != nil {
		t.Errorf("stat %s after the refused rename: %v, want it in place", exe, err)
	}
}

func TestRenameWithin_DoesNotWaitOnAnotherError(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing")

	// A rename that waited on this error would find the file once it
	// appears, and succeed: that is the failure. No clock tells that it
	// did not wait.
	appears := time.AfterFunc(1500*time.Millisecond, func() { _ = os.WriteFile(missing, nil, 0o600) })
	defer appears.Stop()

	err := RenameWithin(missing, missing+"-renamed", 10*time.Second)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("renameWithin of a missing file error = %v, want one that matches fs.ErrNotExist", err)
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

func TestRename_WaitsForAHeldFileToBeReleased(t *testing.T) {
	t.Parallel()

	_, exe := newBuild(t)
	release := holdWithoutDeleteSharing(t, exe)

	// Rename waits BusyWait, two seconds, so a handle that closes after
	// 50 ms lets it finish long before.
	time.AfterFunc(50*time.Millisecond, release)

	if err := Rename(exe, exe+"-renamed"); err != nil {
		t.Fatalf("Rename(%s) while the handle closes error = %v", exe, err)
	}

	if _, err := os.Stat(exe + "-renamed"); err != nil {
		t.Errorf("stat the renamed file: %v", err)
	}
}

func TestIsBusy_RecognizesHowWindowsRefusesAHeldFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "sharing_violation", err: windows.ERROR_SHARING_VIOLATION, want: true},
		{name: "access_denied", err: windows.ERROR_ACCESS_DENIED, want: true},
		{name: "wrapped_in_a_link_error", err: &os.LinkError{Op: "rename", Err: windows.ERROR_SHARING_VIOLATION}, want: true},
		{name: "not_exist", err: fs.ErrNotExist, want: false},
		{name: "file_not_found", err: windows.ERROR_FILE_NOT_FOUND, want: false},
		{name: "no_error", err: nil, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := IsBusy(tc.err); got != tc.want {
				t.Errorf("IsBusy(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
