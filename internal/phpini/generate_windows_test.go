package phpini

import (
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestGenerate_APHPIniThatStaysHeldFailsAfterTheBusyWaitAndLeavesNoTemporaryFile(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	dir := stageBuild(t, h, "8.5", map[string]platformtest.PE{"gd": moduleDLL()})
	ini := filepath.Join(dir, "php.ini")

	writeFile(t, ini, []byte("[PHP]\n"))
	release := platformtest.HoldOpen(t, ini)

	// A Generate that waits the two seconds of production finds the php.ini
	// free after the trap's delay and replaces it, which is the failure. The
	// delay starts when PHP checks the new php.ini, which comes before the
	// rename.
	phpexectest.WatchRuns(t, dir)

	disarm := platformtest.TrapLongWaitOnRun(dir, filepath.Join(dir, phpexectest.RunLog), release)
	_, err := s.Generate(t.Context(), "8.5", dir)

	disarm()

	if !platform.IsBusy(err) {
		t.Fatalf("Generate(8.5, %s) over a php.ini that stays held open error = %v, want the busy error of the rename", dir, err)
	}

	assertNoTempFiles(t, dir)
}
