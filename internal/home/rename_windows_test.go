package home

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// heldFile writes a file that holds "old" in a folder of its own and holds
// it open, and returns its path, the path it is renamed to, and what
// releases it.
func heldFile(t *testing.T) (from, to string, release func()) {
	t.Helper()

	from = filepath.Join(t.TempDir(), "composer.exe")
	writeTestFile(t, from, "old")

	return from, from + "-renamed", platformtest.HoldOpen(t, from)
}

func TestHome_RenameWaitsForAHeldFileAsLongAsTheBusyWaitOfTheHome(t *testing.T) {
	t.Parallel()

	from, to, release := heldFile(t)

	// The wait is a bound: the file goes free after 50 ms.
	time.AfterFunc(50*time.Millisecond, release)

	if err := New(t.TempDir(), Options{BusyWait: 10 * time.Second}).Rename(from, to); err != nil {
		t.Fatalf("Rename(%q) while the handle closes error = %v", from, err)
	}

	assertContent(t, to, "old")
}

func TestHome_RenameGivesUpWhenTheBusyWaitEndsAndLeavesTheFile(t *testing.T) {
	t.Parallel()

	from, to, release := heldFile(t)

	// A rename that waits the two seconds of production finds the file
	// free after the trap's delay and succeeds, which is the failure.
	defer platformtest.TrapLongWait(release)()

	err := New(t.TempDir(), Options{BusyWait: 50 * time.Millisecond}).Rename(from, to)
	if !platform.IsBusy(err) {
		t.Fatalf("Rename(%q) while the file stays open error = %v, want a busy error", from, err)
	}

	assertContent(t, from, "old")

	if _, err := os.Stat(to); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stat %q after a refused rename = %v, want no file", to, err)
	}
}
