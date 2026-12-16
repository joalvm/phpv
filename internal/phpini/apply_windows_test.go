package phpini

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestApplyChanges_NamesTheVersionsAFailedRenameKeeps(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	ini := iniPath(t, h, "8.4")
	old := readFile(t, ini)

	// A program that reads php.ini, like PHP at startup, opens it without
	// delete sharing, and Windows refuses to replace a file open that way.
	release := platformtest.HoldOpen(t, ini)

	// A Service that waits the two seconds of production finds the php.ini
	// free after the trap's delay and replaces it, which is the failure. The
	// delay starts when PHP checks the php.ini of 8.5, the last of the
	// stages, which comes before the rename of the php.ini of 8.4.
	last := versionFolder(t, h, "8.5")
	phpexectest.WatchRuns(t, last)

	disarm := platformtest.TrapLongWaitOnRun(last, filepath.Join(last, phpexectest.RunLog), release)
	got, err := s.ApplyChanges(t.Context(), []Change{gdOn()}, ApplyOptions{})

	disarm()

	renameErr, ok := errors.AsType[*RenameError](err)
	if !ok {
		t.Fatalf("ApplyChanges(gd on) error = %v, want a *RenameError", err)
	}

	if diff := cmp.Diff([]string{"8.4"}, renameErr.Versions); diff != "" {
		t.Errorf("versions that kept their php.ini (-want +got):\n%s", diff)
	}

	want := ApplyResult{Versions: []VersionResult{{Version: "8.4"}, {Version: "8.5", Written: true}}}
	if diff := cmp.Diff(want, got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("ApplyChanges(gd on) result (-want +got):\n%s", diff)
	}

	if layer := string(readFile(t, h.GlobalLayerPath())); !strings.Contains(layer, "gd = true") {
		t.Errorf("global layer = %q, want gd on", layer)
	}

	if text := readFile(t, ini); !bytes.Equal(text, old) {
		t.Errorf("php.ini of 8.4 = %q, want the old one %q", text, old)
	}

	if text := readFile(t, iniPath(t, h, "8.5")); !bytes.Contains(text, []byte("\nextension=php_gd.dll\n")) {
		t.Errorf("php.ini of 8.5 = %q, want gd", text)
	}

	assertNoTempFiles(t, versionFolder(t, h, "8.4"))
}

func TestApplyChanges_WritesNoPHPIniWhenTheLayerCannotBeWritten(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	release := platformtest.HoldOpen(t, h.GlobalLayerPath())

	before := snapshot(t, h.Root())

	// A Service that waits the two seconds of production finds the layer free
	// after the trap's delay and writes it, which is the failure.
	disarm := platformtest.TrapLongWaitOnTemp(filepath.Dir(h.GlobalLayerPath()), release)
	_, err := s.ApplyChanges(t.Context(), []Change{gdOn()}, ApplyOptions{})

	disarm()

	if err == nil {
		t.Errorf("ApplyChanges(gd on) while the global layer is held open error = nil, want an error")
	}

	if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
		t.Errorf("ApplyChanges(gd on) changed the files (-before +after):\n%s", diff)
	}
}

func TestApplyChanges_GoesThroughWhileAnotherProgramHoldsALeftover(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	// The temporary file of a write that another phpv is still making.
	temp := filepath.Join(versionFolder(t, h, "8.5"), ".tmp-php.ini-1234")
	writeFile(t, temp, []byte("[PHP]\n"))
	platformtest.HoldOpen(t, temp)

	if _, err := s.ApplyChanges(t.Context(), []Change{gdOn()}, ApplyOptions{}); err != nil {
		t.Fatalf("ApplyChanges(gd on) with a temporary file that another program holds error = %v, want it to go through", err)
	}

	if text := readFile(t, iniPath(t, h, "8.5")); !bytes.Contains(text, []byte("\nextension=php_gd.dll\n")) {
		t.Errorf("php.ini of 8.5 = %q, want gd", text)
	}
}
