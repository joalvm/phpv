package composer

import (
	"errors"
	"testing"
	"time"
)

func TestCopyLauncher_KeepsTheOldCopyWhenComposerRunsFromIt(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	putLauncher(t, h, "old binary", "v0.0.9")
	holdOpen(t, h.LauncherPath())

	start := time.Now()
	copied, err := newService(h, "").CopyLauncher(writeBinary(t, "new binary"), "v0.1.0")

	assertWithinBusyWait(t, start, "CopyLauncher over a composer.exe that is open")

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
	holdOpen(t, h.LauncherPath())

	start := time.Now()
	copied, err := newService(h, "").RefreshLauncher(writeBinary(t, "new binary"), "v0.1.0")

	assertWithinBusyWait(t, start, "RefreshLauncher over a composer.exe that is open")

	var inUse *launcherInUseError
	if !errors.As(err, &inUse) || copied {
		t.Fatalf("RefreshLauncher over a composer.exe that is open = %v, %v, want false and a launcherInUseError", copied, err)
	}

	assertLauncher(t, h, "old binary", "v0.0.9")
}
