package platformtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestOwnCoverage_ChildWritesItsCoverageToAFolderOfItsOwn(t *testing.T) {
	t.Parallel()

	if testing.CoverMode() == "" {
		t.Skip("the test binary is not built with coverage, so its children write none")
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("find the test binary: %v", err)
	}

	// The folder that go test hands to every test binary and its children.
	shared := t.TempDir()
	editor := NewFakeEditor(t, Keep)

	file := writeFile(t, "start\n")

	child := exec.CommandContext(t.Context(), exe, fakeEditorArg, editor.dir, file)
	child.Env = append(os.Environ(), "GOCOVERDIR="+shared)

	if out, err := child.CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatalf("the fake editor ended with %v and printed %q, want it to end cleanly and print nothing", err, out)
	}

	if entries, err := os.ReadDir(shared); err != nil || len(entries) != 0 {
		t.Errorf("the shared coverage folder holds %d entries (%v), want none: the child has a folder of its own", len(entries), err)
	}

	own, err := filepath.Glob(filepath.Join(editor.dir, "cover-*", "covmeta.*"))
	if err != nil || len(own) != 1 {
		t.Errorf("the coverage folder of the child holds the meta-data files %q (%v), want one", own, err)
	}
}

func TestOwnCoverage_WithoutAnInheritedFolderMakesNoFolder(t *testing.T) {
	t.Parallel()

	if os.Getenv("GOCOVERDIR") != "" {
		t.Skip("GOCOVERDIR is set, as under -cover")
	}

	dir := filepath.Join(t.TempDir(), "cover")

	if err := OwnCoverage(dir); err != nil {
		t.Fatalf("OwnCoverage(%q) error = %v", dir, err)
	}

	if _, err := os.Stat(dir); err == nil {
		t.Errorf("OwnCoverage(%q) made the folder, want none when no coverage is written", dir)
	}
}
