package home

import (
	"context"
	"errors"
	"fmt"

	"github.com/joalvm/phpv/internal/platform"
)

// Lock is the lock of a Home, held by one writer until Release.
type Lock struct {
	file *platform.FileLock
}

// CreateRoot creates the phpv folder when it is missing, as
// platform.CreatePrivateFolder does: only the user, SYSTEM and
// Administrators can write in it. A folder that exists stays as it is.
// Every write that can come first, before any lock, calls it.
func (h Home) CreateRoot() error {
	if err := platform.CreatePrivateFolder(h.root); err != nil {
		return fmt.Errorf("create the phpv folder %s: %w", h.root, err)
	}

	return nil
}

// Lock takes the lock of the Home, so no other phpv writes in it until
// Release, and creates the root folder when it is missing. While another
// writer holds the lock, Lock waits up to the lock wait of Options, then
// returns a *LockedError. When ctx ends first, Lock returns an error that
// names the lock and wraps the error of ctx. The system releases the lock
// when its process ends, even in a crash. No other method of Home takes
// the lock: its caller decides what the lock covers.
func (h Home) Lock(ctx context.Context) (*Lock, error) {
	if err := h.CreateRoot(); err != nil {
		return nil, err
	}

	wait, cancel := context.WithTimeout(ctx, h.lockWait)
	defer cancel()

	path := h.LockPath()

	file, err := platform.LockFile(wait, path)
	if busy, ok := errors.AsType[*platform.LockBusyError](err); ok {
		// The end of the caller's own context is no busy lock: a command
		// the user stopped never reports one.
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("wait for the lock %s: %w", path, ctxErr)
		}

		return nil, &LockedError{Path: path, Err: busy.Err}
	}

	if err != nil {
		return nil, err
	}

	return &Lock{file: file}, nil
}

// Release lets the next writer in. A second Release returns an error that
// matches os.ErrClosed.
func (l *Lock) Release() error {
	return l.file.Unlock()
}
