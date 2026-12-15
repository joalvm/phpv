package selfupdate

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
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestRun_AWinGetInstallGetsNoUpdateAndMakesNoRequest(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.1.0", "v0.1.1")

	key := platformtest.NewUninstallKey(t)
	key.Add("joalvm.phpv_Microsoft.Winget.Source_8wekyb3d8bbwe", map[string]string{
		"WinGetPackageIdentifier": "joalvm.phpv",
		"InstallLocation":         filepath.Dir(u.exe),
	})
	u.opts.UninstallKey = key.Subkey

	got, err := u.run(t)

	want := Result{WinGet: true, Current: "v0.1.0", wingetPackage: "joalvm.phpv"}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(Result{})); err != nil || diff != "" {
		t.Errorf("Run() of a WinGet install = %+v, %v, want %+v (-want +got):\n%s", got, err, want, diff)
	}

	if requests := u.server.Requests(); len(requests) != 0 {
		t.Errorf("a WinGet run asked the server for %v, want no request", requests)
	}

	u.assertUntouched(t)
}

func TestRun_AWinGetPackageElsewhereDoesNotStopTheUpdate(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.1.0", "v0.1.1")

	key := platformtest.NewUninstallKey(t)
	key.Add("joalvm.phpv_Microsoft.Winget.Source_8wekyb3d8bbwe", map[string]string{
		"WinGetPackageIdentifier": "joalvm.phpv",
		"InstallLocation":         t.TempDir(),
	})
	u.opts.UninstallKey = key.Subkey

	got, err := u.run(t)
	if err != nil || !got.Updated || got.WinGet {
		t.Errorf("Run() of a phpv beside a WinGet one = %+v, %v, want an update of the phpv that runs", got, err)
	}

	assertContent(t, u.exe, newPhpv(t))
}

// holdArg asks the test binary, started again, to run until it is killed.
// See TestSelfupdate_HelperProcess.
const holdArg = "hold"

func TestRun_AnUpdateReplacesAPhpvThatRuns(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.1.0", "v0.1.1")

	// phpv.exe is a program that runs while it updates itself, as phpv
	// self-update does: Windows renames it, and refuses to overwrite it.
	copyProgram(t, u.exe)
	startHelper(t, u.exe, t.TempDir())

	got, err := u.run(t)

	want := Result{Current: "v0.1.0", Latest: ptr("v0.1.1"), Updated: true}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(Result{})); err != nil || diff != "" {
		t.Fatalf("Run() of a phpv that runs = %+v, %v, want %+v (-want +got):\n%s", got, err, want, diff)
	}

	assertContent(t, u.exe, newPhpv(t))
	assertEntries(t, filepath.Dir(u.exe), "phpv.exe", "phpv.exe.old")

	if old, err := os.Stat(oldPath(u.exe)); err != nil || old.Size() != programSize(t) {
		t.Errorf("phpv.exe.old of a phpv that runs = %v, %v, want the program that ran", old, err)
	}
}

func TestRun_AnOldPhpvThatStillRunsStopsTheUpdateBeforeAnyDownload(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.1.0", "v0.1.1").withLauncher(t, "v0.1.0")

	// A phpv started before the last update still runs from phpv.exe.old.
	copyProgram(t, oldPath(u.exe))
	startHelper(t, oldPath(u.exe), t.TempDir())

	got, err := u.run(t)

	inUse, ok := errors.AsType[*inUseError](err)
	if !ok || inUse.path != oldPath(u.exe) || got.Updated {
		t.Fatalf("Run() with phpv.exe.old in use = %+v, %v, want an *inUseError for %s", got, err, oldPath(u.exe))
	}

	if requests := u.server.Requests(); len(requests) != 0 {
		t.Errorf("a run stopped by phpv.exe.old in use asked the server for %v, want no request", requests)
	}

	assertContent(t, u.exe, oldPhpv)
	assertEntries(t, filepath.Dir(u.exe), "phpv.exe", "phpv.exe.old")
	assertContent(t, u.home.LauncherPath(), "the old launcher")
}

func TestRun_AnUpdateIsDoneWhenComposerKeepsTheLauncherInUse(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.1.0", "v0.1.1").withLauncher(t, "v0.1.0")
	release := holdOpen(t, u.home.LauncherPath())

	// A run that waits the two seconds of production finds the launcher
	// free after the trap's delay and copies it, which is the failure.
	disarm := platformtest.TrapLongWaitOnTemp(u.home.BinDir(), release)
	got, err := u.run(t)

	disarm()

	want := Result{Current: "v0.1.0", Latest: ptr("v0.1.1"), Updated: true, launcherLater: true}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(Result{}), ignoreLauncherErr()); err != nil || diff != "" {
		t.Fatalf("Run() with a launcher in use = %+v, %v, want %+v (-want +got):\n%s", got, err, want, diff)
	}

	if got.launcherErr == nil {
		t.Error("Run() with a launcher in use kept no error of the copy, want the one that --verbose shows")
	}

	assertContent(t, u.exe, newPhpv(t))
	assertContent(t, u.home.LauncherPath(), "the old launcher")
	assertContent(t, u.home.LauncherVersionPath(), "v0.1.0")
	assertEntries(t, u.home.BinDir(), ".launcher-version", "composer.exe")
}

func TestClean_KeepsAnOldPhpvThatStillRunsAndDeletesItOnceItEnds(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	exe := writeFile(t, filepath.Join(dir, "phpv.exe"), newPhpv(t))

	copyProgram(t, oldPath(exe))
	helper := startHelper(t, oldPath(exe), t.TempDir())

	if err := Clean(exe); err == nil {
		t.Error("Clean() while phpv.exe.old runs = nil, want the error of the deletion")
	}

	assertEntries(t, dir, "phpv.exe", "phpv.exe.old")

	stopHelper(helper)

	// Windows lets go of a program's file a moment after it ends.
	deadline := time.Now().Add(5 * time.Second)
	for err := Clean(exe); err != nil; err = Clean(exe) {
		if time.Now().After(deadline) {
			t.Fatalf("Clean() after phpv.exe.old ended = %v, want nil", err)
		}

		time.Sleep(10 * time.Millisecond)
	}

	assertEntries(t, dir, "phpv.exe")
}

// ignoreLauncherErr leaves out of a comparison the error of the launcher,
// which the test reads on its own.
func ignoreLauncherErr() cmp.Option {
	return cmp.FilterPath(func(p cmp.Path) bool { return p.Last().String() == ".launcherErr" }, cmp.Ignore())
}

// TestSelfupdate_HelperProcess is no test on its own: the Windows tests
// start a copy of the test binary as a phpv.exe that runs until it is
// killed.
func TestSelfupdate_HelperProcess(t *testing.T) {
	t.Parallel()

	if args := flag.Args(); len(args) != 1 || args[0] != holdArg {
		return
	}

	fmt.Println("ready")

	_, _ = io.Copy(io.Discard, os.Stdin)

	os.Exit(0)
}

// startHelper starts program, a copy of the test binary, as a process that
// runs until the test ends, and returns once it runs. Its current folder is
// dir. The helper is killed before the folders of the test are removed.
func startHelper(t *testing.T, program, dir string) *exec.Cmd {
	t.Helper()

	var stderr bytes.Buffer

	helper := exec.CommandContext(t.Context(), program, "-test.run=^TestSelfupdate_HelperProcess$", "--", holdArg)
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

// programSize returns the size of the test binary, which copyProgram copies.
func programSize(t *testing.T) int64 {
	t.Helper()

	info, err := os.Stat(os.Args[0])
	if err != nil {
		t.Fatalf("look for the test binary %s: %v", os.Args[0], err)
	}

	return info.Size()
}

// holdOpen opens the file at path until the test ends or the function it
// returns is called: Windows refuses to rename or delete a file that is
// open this way.
func holdOpen(t *testing.T, path string) (release func()) {
	t.Helper()

	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}

	release = sync.OnceFunc(func() { _ = file.Close() })
	t.Cleanup(release)

	return release
}
