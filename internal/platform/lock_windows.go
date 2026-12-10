package platform

import (
	"context"
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// LockFile opens path, creating the file when it is missing but never its
// folder, and takes an exclusive lock on it with LockFileEx. While another
// holder has the lock, it tries again until ctx ends, then returns a
// *LockBusyError. Windows releases the lock when its process ends, even in
// a crash, so a lock never outlives its run.
func LockFile(ctx context.Context, path string) (*FileLock, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}

	if err := waitForLock(ctx, file, path); err != nil {
		return nil, errors.Join(err, file.Close())
	}

	return &FileLock{file: file, path: path}, nil
}

// tryLockFile takes an exclusive lock on the first byte of file, and
// reports false when another handle holds it.
func tryLockFile(file *os.File) (bool, error) {
	err := windows.LockFileEx(windows.Handle(file.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return true, nil
}

func unlockFile(file *os.File) error {
	return windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, &windows.Overlapped{})
}
