package platform

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// lockHelperArg asks the test binary, started again, to hold a lock until
// it is killed. See TestLockFile_HelperProcess.
const lockHelperArg = "hold-lock"

func TestLockFile_SecondLockWaitsForTheFirst(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), ".lock")
	first := mustLock(t, path)

	assertBusy(t, path)

	unlocked := make(chan struct{})
	unlockErr := make(chan error, 1)

	time.AfterFunc(20*time.Millisecond, func() {
		close(unlocked)
		unlockErr <- first.Unlock()
	})

	// The deadline only ends the test if the lock is never released.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	second, err := LockFile(ctx, path)
	if err != nil {
		t.Fatalf("LockFile(%q) while the first holder unlocks error = %v", path, err)
	}

	select {
	case <-unlocked:
	default:
		t.Errorf("LockFile(%q) took the lock while the first holder had it", path)
	}

	if err := <-unlockErr; err != nil {
		t.Errorf("Unlock of the first lock error = %v", err)
	}

	if err := second.Unlock(); err != nil {
		t.Errorf("Unlock of the second lock error = %v", err)
	}
}

func TestLockFile_PathWithSpacesAndNonASCIILetters(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "phpv ñandú")
	if err := os.Mkdir(folder, 0o750); err != nil {
		t.Fatalf("create %s: %v", folder, err)
	}

	path := filepath.Join(folder, "lock ü")
	lock := mustLock(t, path)

	assertBusy(t, path)

	if err := lock.Unlock(); err != nil {
		t.Errorf("Unlock error = %v", err)
	}

	if _, err := os.Stat(path); err != nil {
		t.Errorf("Stat(%q) after the lock error = %v, want the file created", path, err)
	}
}

func TestLockFile_MissingFolderIsAnError(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "missing")
	path := filepath.Join(folder, ".lock")

	if lock, err := LockFile(t.Context(), path); err == nil {
		_ = lock.Unlock()

		t.Errorf("LockFile(%q) in a missing folder error = nil, want an error", path)
	}

	if _, err := os.Stat(folder); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(%q) after LockFile error = %v, want the folder still missing", folder, err)
	}
}

func TestFileLock_UnlockTwiceIsAnError(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), ".lock")
	lock := mustLock(t, path)

	if err := lock.Unlock(); err != nil {
		t.Fatalf("first Unlock error = %v", err)
	}

	if err := lock.Unlock(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("second Unlock error = %v, want one that matches os.ErrClosed", err)
	}
}

func TestLockFile_ReleasedWhenItsProcessIsKilled(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), ".lock")

	var stderr bytes.Buffer

	holder := exec.CommandContext(t.Context(), os.Args[0],
		"-test.run=^TestLockFile_HelperProcess$", "--", lockHelperArg, path)
	holder.Stderr = &stderr
	// A copy of the test binary writes its coverage to the folder it
	// inherits when it exits: give it one of its own.
	holder.Env = append(os.Environ(), "GOCOVERDIR="+t.TempDir())

	// The helper reads its input until it is killed, so it holds the lock
	// for as long as this pipe stays open.
	if _, err := holder.StdinPipe(); err != nil {
		t.Fatalf("pipe the input of the helper: %v", err)
	}

	stdout, err := holder.StdoutPipe()
	if err != nil {
		t.Fatalf("pipe the output of the helper: %v", err)
	}

	if err := holder.Start(); err != nil {
		t.Fatalf("start the helper: %v", err)
	}

	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || line != "locked\n" {
		_ = holder.Process.Kill()
		_ = holder.Wait()

		t.Fatalf("the helper said %q, %v, want %q\n%s", line, err, "locked\n", stderr.String())
	}

	assertBusy(t, path)

	if err := holder.Process.Kill(); err != nil {
		t.Fatalf("kill the helper: %v", err)
	}

	// Wait reports the kill itself, which is expected.
	_ = holder.Wait()

	// An ended context still takes a free lock: only a busy one waits.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	lock, err := LockFile(ctx, path)
	if err != nil {
		t.Fatalf("LockFile(%q) after its holder was killed error = %v, want the lock at once", path, err)
	}

	if err := lock.Unlock(); err != nil {
		t.Errorf("Unlock error = %v", err)
	}
}

// TestLockFile_HelperProcess is no test on its own:
// TestLockFile_ReleasedWhenItsProcessIsKilled starts the test binary again
// to run it as a process that holds a lock until it is killed.
func TestLockFile_HelperProcess(t *testing.T) {
	t.Parallel()

	args := flag.Args()
	if len(args) != 2 || args[0] != lockHelperArg {
		return
	}

	lock, err := LockFile(t.Context(), args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	fmt.Println("locked")

	_, _ = io.Copy(io.Discard, os.Stdin)

	// Unlock is never reached when the helper is killed. It keeps the lock
	// in use until then, so no finalizer closes its file early.
	_ = lock.Unlock()

	os.Exit(0)
}

func TestTryLockFile_ReportsABusyLockWithoutAnError(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), ".lock")
	holder, other := openLockFile(t, path), openLockFile(t, path)

	if locked, err := tryLockFile(holder); err != nil || !locked {
		t.Fatalf("tryLockFile on a free lock = %v, %v, want true, nil", locked, err)
	}

	if locked, err := tryLockFile(other); err != nil || locked {
		t.Errorf("tryLockFile while another file holds the lock = %v, %v, want false, nil", locked, err)
	}

	if err := unlockFile(holder); err != nil {
		t.Fatalf("unlockFile error = %v", err)
	}

	if locked, err := tryLockFile(other); err != nil || !locked {
		t.Errorf("tryLockFile after the holder unlocked = %v, %v, want true, nil", locked, err)
	}
}

// mustLock takes the lock at path, which must be free.
func mustLock(t *testing.T, path string) *FileLock {
	t.Helper()

	lock, err := LockFile(t.Context(), path)
	if err != nil {
		t.Fatalf("LockFile(%q) error = %v", path, err)
	}

	return lock
}

// assertBusy fails unless LockFile on path, while another holder has it,
// gives up at its deadline with a *LockBusyError for path.
func assertBusy(t *testing.T, path string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()

	lock, err := LockFile(ctx, path)
	if err == nil {
		_ = lock.Unlock()

		t.Fatalf("LockFile(%q) while another holder has it error = nil, want a *LockBusyError", path)
	}

	if busy, ok := errors.AsType[*LockBusyError](err); !ok || busy.Path != path {
		t.Errorf("LockFile(%q) error = %v, want a *LockBusyError for %s", path, err, path)
	}

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("LockFile(%q) error = %v, want one that matches context.DeadlineExceeded", path, err)
	}

	// The message is what the user reads: which lock, and why the wait ended.
	if message := err.Error(); !strings.Contains(message, path) || !strings.Contains(message, context.DeadlineExceeded.Error()) {
		t.Errorf("LockFile(%q) error message = %q, want it to name the lock and say that the deadline passed", path, message)
	}
}

func openLockFile(t *testing.T, path string) *os.File {
	t.Helper()

	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}

	t.Cleanup(func() { _ = file.Close() })

	return file
}
