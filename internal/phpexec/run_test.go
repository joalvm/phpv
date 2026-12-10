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
)

// standInVariable makes the test binary stand in for a PHP that the fake
// cannot be, by the name of its behavior.
const standInVariable = "PHPEXEC_TEST_STAND_IN"

// TestMain runs the tests, or, run as a stand-in, behaves like a PHP that
// hangs, that fails before it runs a line, or that is no PHP at all.
func TestMain(m *testing.M) {
	switch os.Getenv(standInVariable) {
	case "hang":
		time.Sleep(time.Minute)
		os.Exit(0)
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
