package home

import (
	"context"
	"errors"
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

func TestHome_LockReturnsTheEndOfTheCallersContext(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// end returns a context of the caller that ends before the lock
		// wait of the Home runs out.
		end    func(parent context.Context) (context.Context, context.CancelFunc)
		reason error
	}{
		{
			name: "cancelled",
			end: func(parent context.Context) (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(parent)
				time.AfterFunc(10*time.Millisecond, cancel)

				return ctx, cancel
			},
			reason: context.Canceled,
		},
		{
			name: "deadline_of_the_caller",
			end: func(parent context.Context) (context.Context, context.CancelFunc) {
				return context.WithTimeout(parent, 10*time.Millisecond)
			},
			reason: context.DeadlineExceeded,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := New(t.TempDir(), Options{LockWait: testLockWait})
			holder := mustLock(t, h)

			t.Cleanup(func() { _ = holder.Release() })

			ctx, cancel := tc.end(t.Context())
			defer cancel()

			lock, err := h.Lock(ctx)
			if err == nil {
				_ = lock.Release()

				t.Fatalf("Lock while another holder has it and the caller's context ends error = nil, want an error")
			}

			if _, ok := errors.AsType[*LockedError](err); ok {
				t.Errorf("Lock when the caller's context ends error = %v, want no *LockedError", err)
			}

			if !errors.Is(err, tc.reason) {
				t.Errorf("Lock when the caller's context ends error = %v, want one that matches %v", err, tc.reason)
			}

			assertNamesPath(t, err, h.LockPath())
		})
	}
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
	writeTestFile(t, root, "not a folder")

	h := New(root, Options{LockWait: testLockWait})

	lock, err := h.Lock(t.Context())
	if err == nil {
		_ = lock.Release()

		t.Fatalf("Lock with the root %s a file error = nil, want an error", root)
	}

	if _, ok := errors.AsType[*LockedError](err); ok {
		t.Errorf("Lock with the root %s a file error = %v, want no *LockedError", root, err)
	}

	assertContent(t, root, "not a folder")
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

func TestHome_CreateRootMakesTheMissingFolderOnce(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "Usuario ñandú", "phpv")
	h := New(root, Options{})

	for range 2 {
		if err := h.CreateRoot(); err != nil {
			t.Fatalf("CreateRoot() of %s error = %v", root, err)
		}
	}

	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		t.Errorf("Stat(%q) after CreateRoot() = %v, want a folder", root, err)
	}
}
