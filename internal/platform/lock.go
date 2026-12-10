package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

// lockRetryInterval is how long LockFile waits between two tries while
// another holder has the lock.
const lockRetryInterval = 20 * time.Millisecond

// FileLock is an exclusive lock on a file, held until Unlock.
type FileLock struct {
	file *os.File
	path string
}

// Unlock releases the lock and closes its file. A second Unlock returns an
// error that matches os.ErrClosed.
func (l *FileLock) Unlock() error {
	if l.file == nil {
		return fmt.Errorf("unlock %s: %w", l.path, os.ErrClosed)
	}

	file := l.file
	l.file = nil

	err := unlockFile(file)
	if err != nil {
		err = fmt.Errorf("unlock %s: %w", l.path, err)
	}

	return errors.Join(err, file.Close())
}

// LockBusyError reports a lock that another holder kept until the wait for
// it ended. It matches the error of the context, like
// context.DeadlineExceeded, through errors.Is.
type LockBusyError struct {
	Path string
	// Err is the error of the context that ended the wait.
	Err error
}

// Error names the lock and why the wait ended.
func (e *LockBusyError) Error() string {
	return fmt.Sprintf("the lock %s is busy: %v", e.Path, e.Err)
}

// Unwrap returns the error of the context.
func (e *LockBusyError) Unwrap() error {
	return e.Err
}

// waitForLock tries to lock file until it succeeds or ctx ends. The first
// try comes before ctx is read, so a free lock is taken even when ctx has
// already ended.
func waitForLock(ctx context.Context, file *os.File, path string) error {
	ticker := time.NewTicker(lockRetryInterval)
	defer ticker.Stop()

	for {
		locked, err := tryLockFile(file)
		if err != nil {
			return fmt.Errorf("lock %s: %w", path, err)
		}

		if locked {
			return nil
		}

		select {
		case <-ctx.Done():
			return &LockBusyError{Path: path, Err: ctx.Err()}
		case <-ticker.C:
		}
	}
}
