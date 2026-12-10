package home

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// testLockWait bounds a wait that a test expects to end early: it only
// runs out when the lock is never released, which fails the test.
const testLockWait = 5 * time.Second

func TestHome_SecondLockWaitsForTheFirst(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{LockWait: testLockWait})
	first := mustLock(t, h)

	released := make(chan struct{})
	releaseErr := make(chan error, 1)

	time.AfterFunc(20*time.Millisecond, func() {
		close(released)
		releaseErr <- first.Release()
	})

	second, err := h.Lock(t.Context())
	if err != nil {
		t.Fatalf("Lock while the first holder releases error = %v", err)
	}

	select {
	case <-released:
	default:
		t.Errorf("Lock took the lock of %s while the first holder had it", h.Root())
	}

	if err := <-releaseErr; err != nil {
		t.Errorf("Release of the first lock error = %v", err)
	}

	if err := second.Release(); err != nil {
		t.Errorf("Release of the second lock error = %v", err)
	}
}

func TestHome_LockGivesUpWhenTheWaitRunsOut(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	holder := mustLock(t, New(root, Options{LockWait: testLockWait}))

	t.Cleanup(func() { _ = holder.Release() })

	h := New(root, Options{LockWait: 10 * time.Millisecond})

	lock, err := h.Lock(t.Context())
	if err == nil {
		_ = lock.Release()
	}

	assertLocked(t, h, err, context.DeadlineExceeded)
}

func TestHome_LockGivesUpWhenTheCallerCancels(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{LockWait: testLockWait})
	holder := mustLock(t, h)

	t.Cleanup(func() { _ = holder.Release() })

	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(10*time.Millisecond, cancel)

	lock, err := h.Lock(ctx)
	if err == nil {
		_ = lock.Release()
	}

	assertLocked(t, h, err, context.Canceled)
}

func TestHome_LockCreatesAMissingRoot(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "AppData", "Local", "phpv ñandú")
	h := New(root, Options{LockWait: testLockWait})

	lock := mustLock(t, h)
	if err := lock.Release(); err != nil {
		t.Errorf("Release error = %v", err)
	}

	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		t.Errorf("Stat(%q) after Lock = %v, %v, want a folder", root, info, err)
	}

	if _, err := os.Stat(h.LockPath()); err != nil {
		t.Errorf("Stat(%q) after Lock error = %v, want the lock file", h.LockPath(), err)
	}
}

func TestHome_LockFailsWhenTheRootIsAFile(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "phpv")
	if err := os.WriteFile(root, []byte("not a folder"), 0o600); err != nil {
		t.Fatalf("write %s: %v", root, err)
	}

	h := New(root, Options{LockWait: testLockWait})

	lock, err := h.Lock(t.Context())
	if err == nil {
		_ = lock.Release()

		t.Fatalf("Lock with the root %s a file error = nil, want an error", root)
	}

	if _, ok := errors.AsType[*LockedError](err); ok {
		t.Errorf("Lock with the root %s a file error = %v, want no *LockedError", root, err)
	}

	if _, err := os.Stat(h.LockPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(%q) after a failed Lock error = %v, want it missing", h.LockPath(), err)
	}
}

func TestLock_ReleaseTwiceIsAnError(t *testing.T) {
	t.Parallel()

	lock := mustLock(t, New(t.TempDir(), Options{LockWait: testLockWait}))

	if err := lock.Release(); err != nil {
		t.Fatalf("first Release error = %v", err)
	}

	if err := lock.Release(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("second Release error = %v, want one that matches os.ErrClosed", err)
	}
}

func mustLock(t *testing.T, h Home) *Lock {
	t.Helper()

	lock, err := h.Lock(t.Context())
	if err != nil {
		t.Fatalf("Lock of %s error = %v", h.Root(), err)
	}

	return lock
}

// assertLocked fails unless err is a *LockedError for the lock of h whose
// wait ended for the reason given.
func assertLocked(t *testing.T, h Home, err, reason error) {
	t.Helper()

	locked, ok := errors.AsType[*LockedError](err)
	if !ok || locked.Path != h.LockPath() {
		t.Fatalf("Lock while another holder has it error = %v, want a *LockedError for %s", err, h.LockPath())
	}

	if !errors.Is(err, reason) {
		t.Errorf("Lock while another holder has it error = %v, want one that matches %v", err, reason)
	}
}
