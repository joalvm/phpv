package phpexec

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// standInVariable makes the test binary stand in for a PHP that the fake
// cannot be, by the name of its behavior.
const standInVariable = "PHPEXEC_TEST_STAND_IN"

// TestMain runs the tests, or, run as a stand-in, behaves like a PHP that
// hangs, that hangs with a child that holds its output, that outlives a
// short wait and ends on its own, that fails before
// it runs a line, or that is no PHP at all.
func TestMain(m *testing.M) {
	switch os.Getenv(standInVariable) {
	case "hang":
		time.Sleep(time.Minute)
		os.Exit(0)
	case "hang_with_a_child":
		startChild()
		time.Sleep(time.Minute)
		os.Exit(0)
	case "slow":
		time.Sleep(200 * time.Millisecond)
		os.Exit(3)
	case "fail":
		fmt.Print("half a line")
		fmt.Fprint(os.Stderr, "PHP Fatal error:  Out of memory in Unknown on line 0\n")
		os.Exit(255)
	case "other":
		fmt.Print("Usage: other [options]\n")
		os.Exit(0)
	}

	os.Exit(m.Run())
}

// standIn returns a PHP that runs the test binary as a stand-in with the
// behavior of name.
//
// Under -cover, a stand-in writes its coverage to GOCOVERDIR when it exits.
// Each one gets its own folder: on Windows, copies that share a folder can
// fail to rename their files there, and print the error into the output
// the test compares.
func standIn(t *testing.T, name string) PHP {
	t.Helper()

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("find the test binary: %v", err)
	}

	coverDir := t.TempDir()

	php := New(exe)
	php.environ = func() []string {
		return append(os.Environ(), standInVariable+"="+name, "GOCOVERDIR="+coverDir)
	}

	return php
}

func TestPHP_CanceledContextStopsPHP(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	timer := time.AfterFunc(100*time.Millisecond, cancel)

	t.Cleanup(func() { timer.Stop() })

	start := time.Now()
	err := standIn(t, "hang").CheckStartup(ctx, "")

	if !errors.Is(err, context.Canceled) || time.Since(start) > 30*time.Second {
		t.Errorf("CheckStartup of a PHP that hangs = %v after %s, want context.Canceled at once", err, time.Since(start))
	}
}

func TestPHP_PHPThatDoesNotRun(t *testing.T) {
	t.Parallel()

	php := standIn(t, "fail")

	err := php.CheckStartup(t.Context(), "")

	startup, ok := errors.AsType[*StartupError](err)
	if !ok {
		t.Fatalf("CheckStartup of a PHP that fails = %v, want a *StartupError", err)
	}

	want := StartupError{Exe: php.exe, Lines: []string{"half a line", "PHP Fatal error:  Out of memory in Unknown on line 0"}, ExitCode: 255}
	if diff := cmp.Diff(want, *startup); diff != "" {
		t.Errorf("CheckStartup of a PHP that fails (-want +got):\n%s", diff)
	}

	if _, err := php.Modules(t.Context(), ""); err == nil || !strings.Contains(err.Error(), php.exe) || !strings.Contains(err.Error(), "255") {
		t.Errorf("Modules of a PHP that fails = %v, want an error with %s and its exit code", err, php.exe)
	}

	if _, err := php.Settings(t.Context(), ""); err == nil || !strings.Contains(err.Error(), "Out of memory") {
		t.Errorf("Settings of a PHP that fails = %v, want an error with what PHP printed", err)
	}
}

func TestPHP_ProgramThatIsNoPHP(t *testing.T) {
	t.Parallel()

	php := standIn(t, "other")

	err := php.CheckStartup(t.Context(), "")

	startup, ok := errors.AsType[*StartupError](err)
	if !ok {
		t.Fatalf("CheckStartup of a program that is no PHP = %v, want a *StartupError", err)
	}

	want := StartupError{Exe: php.exe, Lines: []string{"Usage: other [options]"}}
	if diff := cmp.Diff(want, *startup); diff != "" {
		t.Errorf("CheckStartup of a program that prints no 1 (-want +got):\n%s", diff)
	}

	if got, err := php.Modules(t.Context(), ""); err == nil || !strings.Contains(err.Error(), php.exe) {
		t.Errorf("Modules of a program that is no PHP = %q, %v; want an error with %s", got, err, php.exe)
	}

	if got, err := php.Settings(t.Context(), ""); err == nil || !strings.Contains(err.Error(), php.exe) {
		t.Errorf("Settings of a program that is no PHP = %v, %v; want an error with %s", got, err, php.exe)
	}
}

func TestPHP_MissingExecutable(t *testing.T) {
	t.Parallel()

	exe := filepath.Join(t.TempDir(), "php.exe")
	php := New(exe)

	calls := []struct {
		name string
		call func() error
	}{
		{name: "modules", call: func() error { _, err := php.Modules(t.Context(), ""); return err }},
		{name: "settings", call: func() error { _, err := php.Settings(t.Context(), ""); return err }},
		{name: "check_startup", call: func() error { return php.CheckStartup(t.Context(), "") }},
	}

	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if err := tc.call(); !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), exe) {
				t.Errorf("%s of %s = %v, want an error with its path that matches fs.ErrNotExist", tc.name, exe, err)
			}
		})
	}
}

// getcwdCode is the code that makes PHP print the folder it started in.
const getcwdCode = "echo getcwd();"

// sameFolder reports whether a and b name the same folder, however each
// one spells its path.
func sameFolder(t *testing.T, a, b string) bool {
	t.Helper()

	infoA, err := os.Stat(a)
	if err != nil {
		t.Fatal(err)
	}

	infoB, err := os.Stat(b)
	if err != nil {
		t.Fatal(err)
	}

	return os.SameFile(infoA, infoB)
}

func TestPHP_CapturedRunsStartInTheFolderOfPHP(t *testing.T) {
	t.Parallel()

	exe := phpexectest.Build(t)
	php := New(exe)

	// The test starts in its package folder. A PHP that kept it would
	// find a file of that folder, like ext\curl.dll, before its own.
	here, err := os.Getwd()
	if err != nil || sameFolder(t, here, filepath.Dir(exe)) {
		t.Fatalf("the test starts in %q, %v; want a folder other than %s, so that the check below tells them apart", here, err, filepath.Dir(exe))
	}

	runs := []struct {
		name string
		run  func() (output, error)
	}{
		{name: "start", run: func() (output, error) { return php.start(t.Context(), "", "-r", getcwdCode) }},
		{name: "start_with_ini", run: func() (output, error) {
			return php.start(t.Context(), writeIni(t, "memory_limit = 96M"), "-r", getcwdCode)
		}},
		{name: "shell", run: func() (output, error) { return php.shell(t.Context(), "-r", getcwdCode) }},
	}

	for _, tc := range runs {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := tc.run()
			if err != nil || got.stderr != "" || got.code != 0 {
				t.Fatalf("%s of PHP = %+v, %v; want exit 0 and no stderr", tc.name, got, err)
			}

			if !sameFolder(t, got.stdout, filepath.Dir(exe)) {
				t.Errorf("%s ran PHP in %q, want the folder of php.exe, %s", tc.name, got.stdout, filepath.Dir(exe))
			}
		})
	}
}

func TestWithoutIniVariables(t *testing.T) {
	t.Parallel()

	environ := []string{
		"PATH=C:\\Windows", "PHPRC=C:\\php", "=C:=C:\\work", "php_ini_scan_dir=C:\\conf.d",
		"PHP_INI_SCAN_DIR=", "PHPRC_OTHER=1", "HOME=/home/user",
	}

	want := []string{"PATH=C:\\Windows", "=C:=C:\\work", "PHPRC_OTHER=1", "HOME=/home/user"}
	if diff := cmp.Diff(want, withoutIniVariables(environ)); diff != "" {
		t.Errorf("withoutIniVariables(%q) (-want +got):\n%s", environ, diff)
	}
}
