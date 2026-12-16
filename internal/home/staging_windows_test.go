package home

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/platform"
)

func TestStaging_CommitGivesUpOnAHeldStagingFolderAfterTheBusyWaitOfTheHome(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{BusyWait: testBusyWait})
	staging := mustStage(t, h, "8.5")
	fillStaging(t, staging, "8.5.13")

	// A terminal opened in the staging folder while the build downloads holds
	// it as its current folder.
	startHelper(t, os.Args[0], staging.Dir())

	err := staging.Commit()
	if inUse, ok := errors.AsType[*StagingInUseError](err); !ok || inUse.Version != "8.5" || !platform.IsBusy(inUse.Err) {
		t.Fatalf("Commit() of %s while a process works in it error = %v, want a *StagingInUseError of 8.5 with the refusal of Windows", staging.Dir(), err)
	}

	assertEntries(t, h.VersionsDir(), ".tmp-8.5")
	assertContent(t, filepath.Join(staging.Dir(), "php.exe"), "8.5.13")
}
