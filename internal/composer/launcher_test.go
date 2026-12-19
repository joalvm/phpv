package composer

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec"
)

// launched is what a run of Launch printed, and the code it returned.
type launched struct {
	code   int
	stdout string
	stderr string
	err    error
}

// launch runs Launch on h with args, typed as the input of Composer, and
// catches the streams.
func launch(t *testing.T, h home.Home, stdin string, args ...string) launched {
	t.Helper()

	var stdout, stderr bytes.Buffer

	streams := phpexec.Streams{Stdin: strings.NewReader(stdin), Stdout: &stdout, Stderr: &stderr}
	code, err := newService(h, "http://127.0.0.1:1").Launch(t.Context(), args, streams)

	return launched{code: code, stdout: stdout.String(), stderr: stderr.String(), err: err}
}

func TestLaunch_RunsComposerPharWithEveryArgumentAsTypedAndReturnsItsExitCode(t *testing.T) {
	t.Parallel()

	h := newHome(t)

	linkPHP(t, h, "")
	writeScriptPhar(t, h, "args", "stdin", "stderr Composer printed this", "exit 3")

	args := []string{"require", "a b", `say "hi"`, "^%PATH%!x!", "--json", "--verbose", "--help", "-n", ""}
	got := launch(t, h, "an answer\n", args...)

	want := launched{code: 3, stdout: strings.Join(args, "\n") + "\nan answer\n", stderr: "Composer printed this\n"}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(launched{})); diff != "" {
		t.Errorf("Launch with %q (-want +got):\n%s", args, diff)
	}
}

// TestLaunch_RunsPHPWithTheEnvironmentOfPhpv does not call t.Parallel: it
// sets variables of the process, which a launcher passes to PHP as they are.
func TestLaunch_RunsPHPWithTheEnvironmentOfPhpv(t *testing.T) {
	scan := t.TempDir()
	if err := os.WriteFile(filepath.Join(scan, "extra.ini"), []byte("memory_limit = 777M\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PHPRC", `C:\php`)
	t.Setenv("PHP_INI_SCAN_DIR", scan)

	h := newHome(t)

	linkPHP(t, h, "")
	writeScriptPhar(t, h, "env PHPRC", "env PHP_INI_SCAN_DIR", "setting memory_limit")

	// The fake PHP skips the php.ini files with -n, and the launcher
	// passes no -n: PHP reads the ones that a PHP run from a shell reads.
	got := launch(t, h, "")

	if want := "PHPRC=C:\\php\nPHP_INI_SCAN_DIR=" + scan + "\n777M\n"; got.err != nil || got.code != 0 || got.stdout != want {
		t.Errorf("Launch = %+v, want exit 0 and stdout %q: PHP gets PHPRC and PHP_INI_SCAN_DIR, and reads the php.ini files of its environment", got, want)
	}
}

// TestLaunch_KeepsTheGlobalPackagesInTheFolderOfComposer does not call
// t.Parallel: it sets variables of the process, which a launcher passes to PHP.
func TestLaunch_KeepsTheGlobalPackagesInTheFolderOfComposer(t *testing.T) {
	tests := []struct {
		name string
		set  bool
	}{
		{name: "composer_home_unset"},
		{name: "composer_home_set_to_another_folder", set: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PHPRC", `C:\php`)
			t.Setenv("COMPOSER_HOME", "")

			if !tc.set {
				if err := os.Unsetenv("COMPOSER_HOME"); err != nil {
					t.Fatal(err)
				}
			} else {
				t.Setenv("COMPOSER_HOME", filepath.Join(t.TempDir(), "somewhere else"))
			}

			h := newHome(t)

			linkPHP(t, h, "")
			writeScriptPhar(t, h, "env COMPOSER_HOME", "env PHPRC")

			got := launch(t, h, "")

			if want := "COMPOSER_HOME=" + h.ComposerDir() + "\nPHPRC=C:\\php\n"; got.err != nil || got.code != 0 || got.stdout != want {
				t.Errorf("Launch = %+v, want exit 0 and stdout %q: Composer keeps its global packages in the phpv folder, and PHPRC reaches PHP unchanged", got, want)
			}
		})
	}
}

func TestLaunchEnviron_AddsTheFolderOfComposerAsTheLastEntry(t *testing.T) {
	t.Setenv("COMPOSER_HOME", `C:\users own`)

	h := newHome(t)
	got := newService(h, "").launchEnviron()
	want := append(os.Environ(), "COMPOSER_HOME="+h.ComposerDir())

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("launchEnviron() (-want +got):\n%s", diff)
	}
}

func TestLaunch_NamesTheMissingPieceInTheOrderOfTheSpec(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		php  bool
		phar bool
		want error
	}{
		{name: "no_php_and_no_phar", want: ErrNoActiveVersion},
		{name: "no_php", phar: true, want: ErrNoActiveVersion},
		{name: "no_phar", php: true, want: ErrNotInstalled},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newHome(t)

			if tc.php {
				linkPHP(t, h, "")
			}

			if tc.phar {
				writeScriptPhar(t, h, "exit 0")
			}

			got := launch(t, h, "")
			if !errors.Is(got.err, tc.want) || got.code != 0 || got.stdout != "" || got.stderr != "" {
				t.Errorf("Launch = %+v, want exit 0, nothing printed, and the error %v", got, tc.want)
			}
		})
	}
}

// TestLaunch_NamesAPHPThatCannotStart does not call t.Parallel: it starts
// a text file as php.exe, the one test of this package that does. A PHP
// that starts and fails gives an exit code and no error, so only a file
// that Windows cannot start reaches the error. Windows Server 2025 fails
// fast in kernel32 when three of these starts run at once, so no other
// test of the package starts one.
func TestLaunch_NamesAPHPThatCannotStart(t *testing.T) {
	h := newHome(t)
	exe := filepath.Join(h.CurrentPath(), phpName)

	if err := os.MkdirAll(h.CurrentPath(), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(exe, []byte("not a program"), 0o600); err != nil {
		t.Fatal(err)
	}

	writeScriptPhar(t, h, "exit 0")

	got := launch(t, h, "")

	failed, ok := errors.AsType[*phpFailedError](got.err)
	if !ok || failed.exe != exe || got.code != 0 {
		t.Errorf("Launch = %+v, want exit 0 and a *phpFailedError of %s", got, exe)
	}
}

func TestLaunch_StopsWhenItsContextEnds(t *testing.T) {
	t.Parallel()

	h := newHome(t)

	linkPHP(t, h, "")
	writeScriptPhar(t, h, "wait "+filepath.Join(t.TempDir(), "never"))

	ctx, cancel := context.WithCancel(t.Context())

	cancel()

	_, err := newService(h, "http://127.0.0.1:1").Launch(ctx, nil, phpexec.Streams{})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Launch with a canceled context = %v, want an error that wraps context.Canceled", err)
	}
}

func TestLaunch_RunsWhileAnotherPhpvHoldsTheLockAndTouchesNothing(t *testing.T) {
	t.Parallel()

	h := newHome(t)

	linkPHP(t, h, "")

	before := writeScriptPhar(t, h, "stdout Composer is running", "exit 0")
	leftover := filepath.Join(h.ComposerDir(), ".tmp-composer.phar-1234")

	if err := os.WriteFile(leftover, []byte("half a download"), 0o600); err != nil {
		t.Fatal(err)
	}

	lock, err := h.Lock(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = lock.Release() })

	got := launch(t, h, "")
	if got.err != nil || got.code != 0 || got.stdout != "Composer is running\n" {
		t.Errorf("Launch while the lock is held = %+v, want Composer to run: a launcher never waits for phpv", got)
	}

	if data, err := os.ReadFile(h.ComposerPharPath()); err != nil || string(data) != before {
		t.Errorf("composer.phar after Launch = %q, %v, want it as it was", data, err)
	}

	if _, err := os.Lstat(leftover); err != nil {
		t.Errorf("the leftover of an earlier run after Launch: %v, want it left: only a writer cleans", err)
	}
}

func TestLaunch_NeedsNoServer(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)
	h := newHome(t)

	linkPHP(t, h, "")
	writeScriptPhar(t, h, "exit 0")

	if _, err := newService(h, server.URL).Launch(t.Context(), nil, phpexec.Streams{}); err != nil {
		t.Fatalf("Launch error = %v, want none", err)
	}

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("the server got %v, want no request: the launcher downloads nothing", requests)
	}
}
