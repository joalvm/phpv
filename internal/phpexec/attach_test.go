package phpexec

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// attached runs the script file that holds lines through php.Attach, with
// args after the file and stdin as its input, and returns the exit code
// and what it printed on stdout and on stderr.
func attached(t *testing.T, php PHP, lines []string, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()

	var out, errs bytes.Buffer

	code, err := php.Attach(t.Context(), append([]string{writeScript(t, lines...)}, args...),
		Streams{Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errs})
	if err != nil {
		t.Fatalf("Attach of a script: %v, want none", err)
	}

	return code, out.String(), errs.String()
}

func TestPHP_AttachPassesEveryArgumentAsTyped(t *testing.T) {
	t.Parallel()

	args := []string{"a b", `say "hi"`, "^%PATH%!x!", "--json", "--verbose", "-h", ""}

	code, stdout, stderr := attached(t, New(phpexectest.Build(t)), []string{"args"}, "", args...)

	if want := strings.Join(args, "\n") + "\n"; code != 0 || stdout != want || stderr != "" {
		t.Errorf("Attach with %q = exit %d, stdout %q, stderr %q; want exit 0, stdout %q and no stderr", args, code, stdout, stderr, want)
	}
}

func TestPHP_AttachReturnsTheExitCodeOfPHPWhateverItIs(t *testing.T) {
	t.Parallel()

	for _, want := range []int{0, 1, 3, 255} {
		code, stdout, stderr := attached(t, New(phpexectest.Build(t)),
			[]string{"stdout partial", "stderr failed", "exit " + strconv.Itoa(want)}, "")

		if code != want || stdout != "partial\n" || stderr != "failed\n" {
			t.Errorf("Attach of a script that exits with %d = exit %d, stdout %q, stderr %q; want that code, and what it printed on each stream", want, code, stdout, stderr)
		}
	}
}

func TestPHP_AttachGivesPHPItsStdin(t *testing.T) {
	t.Parallel()

	code, stdout, _ := attached(t, New(phpexectest.Build(t)), []string{"stdin"}, "an answer\nof two lines\n")

	if want := "an answer\nof two lines\n"; code != 0 || stdout != want {
		t.Errorf("Attach of a script that copies stdin = exit %d, stdout %q; want exit 0 and %q", code, stdout, want)
	}
}

func TestPHP_AttachKeepsTheEnvironmentOfPhpvWithItsIniVariables(t *testing.T) {
	t.Parallel()

	php := New(phpexectest.Build(t))
	php.environ = func() []string {
		return append(os.Environ(), `PHPRC=C:\php`, `PHP_INI_SCAN_DIR=C:\scan`, "PHPV_OTHER=kept")
	}

	code, stdout, _ := attached(t, php, []string{"env PHPRC", "env PHP_INI_SCAN_DIR", "env PHPV_OTHER"}, "")

	if want := "PHPRC=C:\\php\nPHP_INI_SCAN_DIR=C:\\scan\nPHPV_OTHER=kept\n"; code != 0 || stdout != want {
		t.Errorf("Attach of a script that prints its variables = exit %d, stdout %q; want exit 0 and %q: PHP gets every one", code, stdout, want)
	}
}

func TestPHP_AttachKeepsTheFolderOfTheCaller(t *testing.T) {
	t.Parallel()

	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	exe := phpexectest.Build(t)
	if sameFolder(t, here, filepath.Dir(exe)) {
		t.Fatalf("the test starts in %s, the folder of php.exe; want another one, so that the check below tells them apart", here)
	}

	var out bytes.Buffer

	code, err := New(exe).Attach(t.Context(), []string{"-r", getcwdCode}, Streams{Stdout: &out})
	if err != nil || code != 0 {
		t.Fatalf("Attach of php -r %q = exit %d, %v; want exit 0 and no error", getcwdCode, code, err)
	}

	if !sameFolder(t, out.String(), here) {
		t.Errorf("Attach ran PHP in %q, want the folder of the caller, %s: the Composer launcher runs in the project", out.String(), here)
	}
}

func TestPHP_AttachReadsThePhpIniAsPHPDoesFromAShell(t *testing.T) {
	t.Parallel()

	scan := t.TempDir()
	if err := os.WriteFile(filepath.Join(scan, "extra.ini"), []byte("memory_limit = 777M\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	php := New(phpexectest.Build(t))
	php.environ = func() []string { return append(os.Environ(), "PHP_INI_SCAN_DIR="+scan) }

	// PHP skips the folder that PHP_INI_SCAN_DIR names when it gets -n.
	code, stdout, _ := attached(t, php, []string{"setting memory_limit"}, "")

	if code != 0 || stdout != "777M\n" {
		t.Errorf("Attach of a script that prints memory_limit = exit %d, stdout %q; want exit 0 and 777M, from the folder of PHP_INI_SCAN_DIR: no -n", code, stdout)
	}
}

func TestPHP_AttachHandsAFileStreamToPHPAsThatFile(t *testing.T) {
	t.Parallel()

	input := filepath.Join(t.TempDir(), "input.txt")
	if err := os.WriteFile(input, []byte("typed\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	stdin, err := os.Open(input)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = stdin.Close() }()

	output := filepath.Join(t.TempDir(), "output.txt")

	stdout, err := os.Create(output)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = stdout.Close() }()

	script := writeScript(t, "stdin", "stdout and printed")

	code, err := New(phpexectest.Build(t)).Attach(t.Context(), []string{script}, Streams{Stdin: stdin, Stdout: stdout})
	if err != nil || code != 0 {
		t.Fatalf("Attach with files = exit %d, %v; want exit 0 and no error", code, err)
	}

	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}

	if want := "typed\nand printed\n"; string(got) != want {
		t.Errorf("the file that PHP got as stdout holds %q, want %q", got, want)
	}
}

func TestPHP_AttachRunsWithoutStreams(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "stdout nobody reads this", "stdin", "exit 4")

	if code, err := New(phpexectest.Build(t)).Attach(t.Context(), []string{script}, Streams{}); code != 4 || err != nil {
		t.Errorf("Attach with no streams = exit %d, %v; want exit 4 and no error", code, err)
	}
}

// TestPHP_AttachFailsWhenPHPCannotStart does not call t.Parallel, and nor
// do its subtests: it starts a text file as php.exe, the one test of this
// package that does. A PHP that starts and fails gives an exit code and no
// error, so only a file that Windows cannot start reaches the error.
// Windows Server 2025 fails fast in kernel32 when three of these starts run
// at once, so no other test of the package starts one.
func TestPHP_AttachFailsWhenPHPCannotStart(t *testing.T) {
	notAProgram := filepath.Join(t.TempDir(), "php.exe")
	if err := os.WriteFile(notAProgram, []byte("not a program"), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		exe  string
		want error
	}{
		{name: "missing", exe: filepath.Join(t.TempDir(), "php.exe"), want: fs.ErrNotExist},
		{name: "not_a_program", exe: notAProgram},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, err := New(tc.exe).Attach(t.Context(), []string{"composer.phar"}, Streams{})

			if err == nil || code != 0 || !strings.Contains(err.Error(), tc.exe) || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Errorf("Attach of %s = exit %d, %v; want exit 0 and an error with its path, matching %v", tc.exe, code, err, tc.want)
			}
		})
	}
}

func TestPHP_AttachStopsWhenItsContextEnds(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "wait "+filepath.Join(t.TempDir(), "never"))
	ctx, cancel := context.WithCancel(t.Context())

	cancel()

	code, err := New(phpexectest.Build(t)).Attach(ctx, []string{script}, Streams{})
	if !errors.Is(err, context.Canceled) || code != 0 {
		t.Errorf("Attach with a canceled context = exit %d, %v; want exit 0 and an error that wraps context.Canceled", code, err)
	}
}

func TestPHP_AStoppedAttachWhoseChildHoldsItsOutputEndsTheRun(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "child.pid")
	php := standIn(t, "hang_with_a_child")
	environ := php.environ
	php.environ = func() []string { return append(environ(), childVariable+"="+path) }

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	ended := make(chan error, 1)

	go func() {
		// A stream that is no file is copied, and the child holds its pipe.
		_, err := php.Attach(ctx, nil, Streams{Stdout: &bytes.Buffer{}})
		ended <- err
	}()

	stopWithTest(t, waitForPid(t, path))
	cancel()

	select {
	case err := <-ended:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Attach that its caller stopped error = %v, want %v", err, context.Canceled)
		}
	case <-time.After(20 * time.Second):
		t.Errorf("Attach still runs 20 seconds after its PHP was stopped: it waits for the child that holds the output")
	}
}

func TestPHP_WithDirStartsAttachInTheFolderItNames(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "beside.txt")

	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	php := New(phpexectest.Build(t))
	script := writeScript(t, "wait beside.txt")

	code, err := php.WithDir(dir).Attach(t.Context(), []string{script}, Streams{})
	if code != 0 || err != nil {
		t.Errorf("Attach in %s of a script that waits for a file there = exit %d, %v, want exit 0 at once", dir, code, err)
	}
}
