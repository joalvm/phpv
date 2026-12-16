package download

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// busyDestination writes a php.zip that holds "an old build" and holds it
// open, and returns its path, the folder and what releases it.
func busyDestination(t *testing.T) (dest, dir string, release func()) {
	t.Helper()

	dir = t.TempDir()
	writeFolder(t, dir, map[string]string{"php.zip": "an old build"})

	dest = filepath.Join(dir, "php.zip")

	return dest, dir, platformtest.HoldOpen(t, dest)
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
	dest, dir, release := busyDestination(t)

	opts := fast()
	opts.BusyWait = 50 * time.Millisecond

	// A download that waits the two seconds of production finds the
	// destination free after the trap's delay and replaces it, which is the
	// failure.
	defer platformtest.TrapLongWaitOnTemp(dir, release)()

	err := New(opts).File(t.Context(), server.URL, dest, "")

	replace, ok := errors.AsType[*ReplaceError](err)
	if !ok || replace.URL != server.URL || replace.Dest != dest || !platform.IsBusy(replace.Err) {
		t.Fatalf("File(%s, %q) over a destination that stays open error = %v, want a *ReplaceError of that URL and destination, busy", server.URL, dest, err)
	}

	if diff := cmp.Diff(map[string]string{"php.zip": "an old build"}, files(t, dir)); diff != "" {
		t.Errorf("File(%s, %q) left (-want +got):\n%s", server.URL, dest, diff)
	}
}
