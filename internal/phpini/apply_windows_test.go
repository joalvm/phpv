package phpini

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"golang.org/x/sys/windows"
)

func TestApply_NamesTheVersionsAFailedRenameKeeps(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	ini := iniPath(t, h, "8.4")
	old := readFile(t, ini)

	// A program that reads php.ini, like PHP at startup, opens it without
	// delete sharing, and Windows refuses to replace a file open that way.
	holdOpen(t, ini)

	got, err := s.Apply(t.Context(), gdOn(), ApplyOptions{})

	renameErr, ok := errors.AsType[*RenameError](err)
	if !ok {
		t.Fatalf("Apply(gd on) error = %v, want a *RenameError", err)
	}

	if diff := cmp.Diff([]string{"8.4"}, renameErr.Versions); diff != "" {
		t.Errorf("versions that kept their php.ini (-want +got):\n%s", diff)
	}

	want := ApplyResult{Versions: []VersionResult{{Version: "8.4"}, {Version: "8.5", Written: true}}}
	if diff := cmp.Diff(want, got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("Apply(gd on) result (-want +got):\n%s", diff)
	}

	if layer := string(readFile(t, h.GlobalLayerPath())); !strings.Contains(layer, "gd = true") {
		t.Errorf("global layer = %q, want gd on", layer)
	}

	if text := readFile(t, ini); !bytes.Equal(text, old) {
		t.Errorf("php.ini of 8.4 = %q, want the old one %q", text, old)
	}

	if text := readFile(t, iniPath(t, h, "8.5")); !bytes.Contains(text, []byte("\nextension=gd\n")) {
		t.Errorf("php.ini of 8.5 = %q, want gd", text)
	}

	entries, err := os.ReadDir(versionFolder(t, h, "8.4"))
	if err != nil {
		t.Fatalf("list the folder of 8.4: %v", err)
	}

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".tmp-") {
			t.Errorf("folder of 8.4 holds %s, want no temporary file left", entry.Name())
		}
	}
}

func TestApply_WritesNoPHPIniWhenTheLayerCannotBeWritten(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	holdOpen(t, h.GlobalLayerPath())

	before := snapshot(t, h.Root())

	if _, err := s.Apply(t.Context(), gdOn(), ApplyOptions{}); err == nil {
		t.Errorf("Apply(gd on) while the global layer is held open error = nil, want an error")
	}

	if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
		t.Errorf("Apply(gd on) changed the files (-before +after):\n%s", diff)
	}
}

// holdOpen opens path for reading, sharing reads and writes but not
// deletes, until the test ends.
func holdOpen(t *testing.T, path string) {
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

	t.Cleanup(func() { _ = windows.CloseHandle(handle) })
}
