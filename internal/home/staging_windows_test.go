package home

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestStaging_CommitGivesUpOnAHeldStagingFolderAfterTheBusyWaitOfTheHome(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{BusyWait: testBusyWait})
	staging := mustStage(t, h, "8.5")
	fillStaging(t, staging, "8.5.13")

	// A terminal opened in the staging folder while the build downloads
	// holds it as its current folder. A commit that waits the 2 seconds of
	// production finds the folder free after the trap's delay and moves it,
	// which is the failure.
	helper := startHelper(t, os.Args[0], staging.Dir())
	disarm := platformtest.TrapLongWait(func() { stopHelper(helper) })

	err := staging.Commit()

	disarm()

	if !platform.IsBusy(err) {
		t.Fatalf("Commit() of %s while a process works in it error = %v, want the refusal of Windows", staging.Dir(), err)
	}

	assertEntries(t, h.VersionsDir(), ".tmp-8.5")
	assertContent(t, filepath.Join(staging.Dir(), "php.exe"), "8.5.13")
}
