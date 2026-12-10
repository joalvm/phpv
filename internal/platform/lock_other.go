//go:build !windows

package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"
)

// LockFile opens path, creating the file when it is missing but never its
// folder, and takes an exclusive lock on it with flock. While another
// holder has the lock, it tries again until ctx ends, then returns a
// *LockBusyError. The system releases the lock when its process ends, even
// in a crash, so a lock never outlives its run.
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

// tryLockFile takes an exclusive flock on file, and reports false when
// another open file holds it. flock, unlike fcntl locks, also keeps out a
// second open file of the same process.
func tryLockFile(file *os.File) (bool, error) {
	err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return true, nil
}

func unlockFile(file *os.File) error {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
}
