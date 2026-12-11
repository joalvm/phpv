package platformtest

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// releasedHelperArg asks the test binary, started again, to run as a
// program that a test let go. See TestOwnCoverage_HelperProcess.
const releasedHelperArg = "released"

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

// TestOwnCoverage_HelperProcess is no test on its own: the test of a
// program that was let go starts the test binary again to run it.
func TestOwnCoverage_HelperProcess(t *testing.T) {
	args := flag.Args()
	if len(args) != 1 || args[0] != releasedHelperArg {
		return
	}

	if err := OwnCoverage(""); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	fmt.Println("released")
	os.Exit(0)
}

func TestOwnCoverage_ReleasedChildWritesNoCoverageToTheFolderItInherited(t *testing.T) {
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

	child := exec.CommandContext(t.Context(), exe, "-test.run=^TestOwnCoverage_HelperProcess$", "--", releasedHelperArg)
	child.Env = append(os.Environ(), "GOCOVERDIR="+shared)

	// The line shows that the child ran as the program that was let go.
	// What it says on stderr, that it writes no coverage, is the runtime's.
	if out, err := child.Output(); err != nil || string(out) != "released\n" {
		t.Fatalf("the released child ended with %v and printed %q, want it to end cleanly and print %q", err, out, "released\n")
	}

	if entries, err := os.ReadDir(shared); err != nil || len(entries) != 0 {
		t.Errorf("the inherited coverage folder holds %d entries (%v), want none: a child that was let go writes no coverage", len(entries), err)
	}
}
