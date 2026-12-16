package composer

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestCopyLauncher_KeepsTheOldCopyWhenComposerRunsFromIt(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	putLauncher(t, h, "old binary", "v0.0.9")

	// A copy that waits the two seconds of production finds composer.exe
	// free after the trap's delay and replaces it, which is the failure.
	disarm := platformtest.TrapLongWaitOnTemp(h.BinDir(), platformtest.HoldOpen(t, h.LauncherPath()))
	copied, err := newService(h, "").CopyLauncher(writeBinary(t, "new binary"), "v0.1.0")

	disarm()

	var inUse *launcherInUseError
	if !errors.As(err, &inUse) || copied || inUse.path != h.LauncherPath() {
		t.Fatalf("CopyLauncher over a composer.exe that is open = %v, %v, want false and a launcherInUseError for %s", copied, err, h.LauncherPath())
	}

	// The temporary copy is gone: bin holds the old copy and its version
	// file alone.
	assertLauncher(t, h, "old binary", "v0.0.9")
}

func TestRefreshLauncher_ReturnsTheErrorWhenComposerRunsFromTheCopy(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	putLauncher(t, h, "old binary", "v0.0.9")

	disarm := platformtest.TrapLongWaitOnTemp(h.BinDir(), platformtest.HoldOpen(t, h.LauncherPath()))
	copied, err := newService(h, "").RefreshLauncher(writeBinary(t, "new binary"), "v0.1.0")

	disarm()

	var inUse *launcherInUseError
	if !errors.As(err, &inUse) || copied {
		t.Fatalf("RefreshLauncher over a composer.exe that is open = %v, %v, want false and a launcherInUseError", copied, err)
	}

	assertLauncher(t, h, "old binary", "v0.0.9")
}

func TestRefreshLauncher_CopiesNothingWhileAComposerRunsFromTheCopy(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	putLauncher(t, h, "", "v0.0.9")

	// Windows holds the file of a program that runs as it holds a DLL that a
	// program loaded: nothing writes over it, and its name can change.
	platformtest.LoadDLL(t, h.LauncherPath())

	// A copy would fail on this binary first, and with another error.
	gone := filepath.Join(t.TempDir(), "gone.exe")

	copied, err := newService(h, "").RefreshLauncher(gone, "v0.1.0")
	if copied || !IsLauncherInUse(err) {
		t.Errorf("RefreshLauncher while a Composer runs = %v, %v, want false and a launcherInUseError before any copy", copied, err)
	}
}
