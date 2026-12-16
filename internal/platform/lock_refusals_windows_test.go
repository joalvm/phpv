package platform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestWaitForLock_AClosedFileFailsAtOnceInsteadOfWaiting(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), ".lock")
	file := openLockFile(t, path)

	if err := file.Close(); err != nil {
		t.Fatalf("Close(%q) error = %v", path, err)
	}

	// A wait that took the failure for a busy lock would end only here.
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()

	err := waitForLock(ctx, file, path)
	if _, busy := errors.AsType[*LockBusyError](err); busy || !errors.Is(err, windows.ERROR_INVALID_HANDLE) {
		t.Errorf("waitForLock on a closed file error = %v, want one that matches ERROR_INVALID_HANDLE and is no *LockBusyError", err)
	}

	if err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("waitForLock(%q) error = %v, want one that names the lock", path, err)
	}
}

func TestFileLock_UnlockOfAFileThatWasClosedUnderItReportsItAndReleasesTheLock(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), ".lock")
	lock := mustLock(t, path)

	if err := lock.file.Close(); err != nil {
		t.Fatalf("Close(%q) error = %v", path, err)
	}

	err := lock.Unlock()
	if !errors.Is(err, windows.ERROR_INVALID_HANDLE) || !strings.Contains(err.Error(), path) {
		t.Errorf("Unlock of a lock whose file was closed error = %v, want one that matches ERROR_INVALID_HANDLE and names %s", err, path)
	}

	if err := lock.Unlock(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("second Unlock error = %v, want one that matches os.ErrClosed: the failed one still ended the lock", err)
	}

	// The handle went away with the file, so the lock is free.
	if err := mustLock(t, path).Unlock(); err != nil {
		t.Errorf("Unlock of the lock taken again error = %v", err)
	}
}
