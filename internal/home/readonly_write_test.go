package home

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// assertReadOnlyError fails unless err is a *ReadOnlyError that names path.
func assertReadOnlyError(t *testing.T, err error, path string) {
	t.Helper()

	if readOnly, ok := errors.AsType[*ReadOnlyError](err); !ok || readOnly.Path != path {
		t.Errorf("error = %v, want a *ReadOnlyError for %s", err, path)
	}
}

func TestWriteFile_StopsAtAReadOnlyFileWithoutWaitingForIt(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "php.ini")
	writeTestFile(t, path, "memory_limit = 128M\n")
	platformtest.ReadOnly(t, path)

	// Windows refuses a rename onto a read-only file as access denied,
	// which a rename takes for a busy file and tries again for the busy
	// wait of the Home: the error must come before that wait.
	busyWait := 10 * time.Second

	start := time.Now()
	err := New(t.TempDir(), Options{BusyWait: busyWait}).WriteFile(path, []byte("memory_limit = -1\n"))

	assertReadOnlyError(t, err, path)
	assertNamesPath(t, err, path)

	if elapsed := time.Since(start); elapsed > busyWait/2 {
		t.Errorf("WriteFile(%q) of a read-only file took %v, want it to stop before the busy wait of %v", path, elapsed, busyWait)
	}

	assertContent(t, path, "memory_limit = 128M\n")
	assertEntries(t, dir, "php.ini")
}

func TestHome_RenameStopsAtAReadOnlyTargetWithoutWaitingForIt(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	from := filepath.Join(dir, ".tmp-php.ini")
	to := filepath.Join(dir, "php.ini")
	writeTestFile(t, from, "memory_limit = -1\n")
	writeTestFile(t, to, "memory_limit = 128M\n")
	platformtest.ReadOnly(t, to)

	busyWait := 10 * time.Second

	start := time.Now()
	err := New(t.TempDir(), Options{BusyWait: busyWait}).Rename(from, to)

	assertReadOnlyError(t, err, to)

	if elapsed := time.Since(start); elapsed > busyWait/2 {
		t.Errorf("Rename onto a read-only file took %v, want it to stop before the busy wait of %v", elapsed, busyWait)
	}

	assertContent(t, to, "memory_limit = 128M\n")
	assertContent(t, from, "memory_limit = -1\n")
}

func TestHome_RenameReplacesAFileThatCanBeWritten(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	from := filepath.Join(dir, ".tmp-php.ini")
	to := filepath.Join(dir, "php.ini")
	writeTestFile(t, from, "memory_limit = -1\n")
	writeTestFile(t, to, "memory_limit = 128M\n")

	if err := New(t.TempDir(), Options{}).Rename(from, to); err != nil {
		t.Fatalf("Rename onto a file that can be written error = %v", err)
	}

	assertContent(t, to, "memory_limit = -1\n")

	if _, err := os.Stat(from); err == nil {
		t.Errorf("%s exists after the rename, want it gone", from)
	}
}
