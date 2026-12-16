package phpini

import (
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestGenerate_APHPIniThatStaysHeldFailsAfterTheBusyWaitAndLeavesNoTemporaryFile(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	dir := stageBuild(t, h, "8.5", map[string]platformtest.PE{"gd": moduleDLL()})
	ini := filepath.Join(dir, "php.ini")

	writeFile(t, ini, []byte("[PHP]\n"))
	platformtest.HoldOpen(t, ini)

	_, err := s.Generate(t.Context(), "8.5", dir)

	if !platform.IsBusy(err) {
		t.Fatalf("Generate(8.5, %s) over a php.ini that stays held open error = %v, want the busy error of the rename", dir, err)
	}

	assertNoTempFiles(t, dir)
}
