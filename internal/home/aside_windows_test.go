package home

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// holdArg asks the test binary, started again, to run until it is killed.
// See TestHome_HelperProcess.
const holdArg = "hold"

func TestHome_SetAsideRefusesAFolderInUse(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	version := filepath.Join(h.VersionsDir(), "8.5")
	makeFolders(t, version)
	writeTestFile(t, filepath.Join(version, "php.exe"), "8.5.12")

	// A terminal open in the version folder holds it as its current folder.
	startHelper(t, os.Args[0], version)

	aside, err := h.SetAside("8.5")

	inUse, ok := errors.AsType[*InUseError](err)
	if !ok || inUse.Path != version {
		t.Fatalf("SetAside(%q) while a process works in %s = %+v, %v, want an *InUseError for it", "8.5", version, aside, err)
	}

	assertEntries(t, h.VersionsDir(), "8.5")
	assertContent(t, filepath.Join(version, "php.exe"), "8.5.12")
}

func TestAside_RemoveKeepsAFolderAProgramRunsFrom(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	version := filepath.Join(h.VersionsDir(), "8.5")
	makeFolders(t, version, "ext")
	writeTestFile(t, filepath.Join(version, "php.ini"), "memory_limit = -1\n")
	writeTestFile(t, filepath.Join(version, "ext", "php_curl.dll"), "curl")

	// php.exe runs from the version folder, with its current folder
	// elsewhere, like a php -S started before an update.
	php := filepath.Join(version, "php.exe")
	copyProgram(t, php)
	startHelper(t, php, h.Root())

	aside := mustSetAside(t, h, "8.5")

	removed, err := aside.Remove()
	if err != nil || removed {
		t.Fatalf("Remove() of %s while its php.exe runs = %v, %v, want false, nil", aside.Path(), removed, err)
	}

	assertEntries(t, aside.Path(), "ext", "php.exe", "php.ini")
	assertContent(t, filepath.Join(aside.Path(), "php.ini"), "memory_limit = -1\n")
	assertContent(t, filepath.Join(aside.Path(), "ext", "php_curl.dll"), "curl")
}

// TestHome_HelperProcess is no test on its own: the Windows tests start the
// test binary again, or a copy of it, as a process that holds a folder
// until it is killed.
func TestHome_HelperProcess(t *testing.T) {
	t.Parallel()

	if args := flag.Args(); len(args) != 1 || args[0] != holdArg {
		return
	}

	fmt.Println("ready")

	_, _ = io.Copy(io.Discard, os.Stdin)

	os.Exit(0)
}

// startHelper starts program, the test binary or a copy of it, as a
// helper process whose current folder is dir, and returns once it runs.
// The helper is killed when the test ends, before its folders are removed.
func startHelper(t *testing.T, program, dir string) *exec.Cmd {
	t.Helper()

	var stderr bytes.Buffer

	helper := exec.CommandContext(t.Context(), program, "-test.run=^TestHome_HelperProcess$", "--", holdArg)
	helper.Dir = dir
	helper.Stderr = &stderr
	// A copy of the test binary writes its coverage to the folder it
	// inherits when it exits: give it one of its own.
	helper.Env = append(os.Environ(), "GOCOVERDIR="+t.TempDir())

	// The helper reads its input until it is killed, so it runs for as
	// long as this pipe stays open.
	if _, err := helper.StdinPipe(); err != nil {
		t.Fatalf("pipe the input of the helper: %v", err)
	}

	stdout, err := helper.StdoutPipe()
	if err != nil {
		t.Fatalf("pipe the output of the helper: %v", err)
	}

	if err := helper.Start(); err != nil {
		t.Fatalf("start %s in %s: %v", program, dir, err)
	}

	t.Cleanup(func() { stopHelper(helper) })

	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("the helper said %q, %v, want %q\n%s", line, err, "ready\n", stderr.String())
	}

	return helper
}

// stopHelper kills the helper and waits until it ends. Wait reports the
// kill itself, and a second call reports the first one, which is expected.
func stopHelper(helper *exec.Cmd) {
	_ = helper.Process.Kill()
	_ = helper.Wait()
}

// copyProgram copies the test binary to path, so a helper runs from there.
func copyProgram(t *testing.T, path string) {
	t.Helper()

	program, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatalf("read the test binary %s: %v", os.Args[0], err)
	}

	if err := os.WriteFile(path, program, 0o700); err != nil {
		t.Fatalf("copy the test binary to %s: %v", path, err)
	}
}
