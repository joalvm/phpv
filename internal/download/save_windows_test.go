package download

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/sys/windows"

	"github.com/joalvm/phpv/internal/platform"
)

// holdOpen opens path for reading, sharing reads and writes but not
// deletes, as a program that runs a file does, until the test ends or the
// function it returns is called.
func holdOpen(t *testing.T, path string) (release func()) {
	t.Helper()

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}

	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}

	release = sync.OnceFunc(func() { _ = windows.CloseHandle(handle) })
	t.Cleanup(release)

	return release
}

// busyDestination writes a php.zip that holds "an old build" and holds it
// open, and returns its path, the folder and what releases it.
func busyDestination(t *testing.T) (dest, dir string, release func()) {
	t.Helper()

	dir = t.TempDir()
	writeFolder(t, dir, map[string]string{"php.zip": "an old build"})

	dest = filepath.Join(dir, "php.zip")

	return dest, dir, holdOpen(t, dest)
}

func TestFile_ABusyDestinationThatIsReleasedInTimeIsReplacedOnARetry(t *testing.T) {
	t.Parallel()

	server, _ := serve(t, text(t, "a new build"))
	dest, dir, release := busyDestination(t)

	opts := fast()
	opts.BusyWait = 10 * time.Second

	// The wait is a bound: the destination goes free after 50 ms.
	time.AfterFunc(50*time.Millisecond, release)

	if err := New(opts).File(t.Context(), server.URL, dest, ""); err != nil {
		t.Fatalf("File(%s, %q) over a destination that is released error = %v", server.URL, dest, err)
	}

	if diff := cmp.Diff(map[string]string{"php.zip": "a new build"}, files(t, dir)); diff != "" {
		t.Errorf("File(%s, %q) left (-want +got):\n%s", server.URL, dest, diff)
	}
}

func TestFile_ADestinationThatStaysBusyIsAReplaceErrorThatKeepsItAfterTheWait(t *testing.T) {
	t.Parallel()

	server, _ := serve(t, text(t, "a new build"))
	dest, dir, _ := busyDestination(t)

	opts := fast()
	opts.BusyWait = 50 * time.Millisecond
	start := time.Now()

	err := New(opts).File(t.Context(), server.URL, dest, "")

	replace, ok := errors.AsType[*ReplaceError](err)
	if !ok || replace.URL != server.URL || replace.Dest != dest || !platform.IsBusy(replace.Err) {
		t.Fatalf("File(%s, %q) over a destination that stays open error = %v, want a *ReplaceError of that URL and destination, busy", server.URL, dest, err)
	}

	if diff := cmp.Diff(map[string]string{"php.zip": "an old build"}, files(t, dir)); diff != "" {
		t.Errorf("File(%s, %q) left (-want +got):\n%s", server.URL, dest, diff)
	}

	// The production wait is two seconds: a wait of 50 ms ends well before.
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("File(%s, %q) took %v with a busy wait of %v, want it to end with the wait", server.URL, dest, elapsed, opts.BusyWait)
	}
}
