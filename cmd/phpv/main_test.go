package main

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// TestMain_ExitCodes builds phpv once into a temporary folder, the only
// way to test what crosses os.Exit, and runs each case on that binary.
func TestMain_ExitCodes(t *testing.T) {
	t.Parallel()

	bin := filepath.Join(t.TempDir(), "phpv.exe")

	out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	t.Run("version_exits_zero", func(t *testing.T) {
		t.Parallel()

		out, err := exec.CommandContext(t.Context(), bin, "--version").Output()
		if err != nil {
			t.Fatalf("phpv --version: %v", err)
		}

		if len(out) == 0 {
			t.Errorf("phpv --version printed nothing, want its version")
		}
	})

	t.Run("bad_usage_exits_two", func(t *testing.T) {
		t.Parallel()

		err := exec.CommandContext(t.Context(), bin, "--bogus").Run()

		exitErr, ok := errors.AsType[*exec.ExitError](err)
		if !ok || exitErr.ExitCode() != 2 {
			t.Errorf("phpv --bogus error = %v, want exit code 2", err)
		}
	})

	t.Run("piped_stdout_prints_no_color", func(t *testing.T) {
		t.Parallel()

		cmd := exec.CommandContext(t.Context(), bin, "ext", "list")
		cmd.Env = append(cmd.Environ(), "PHPV_HOME="+t.TempDir(), "PHPV_LANG=en", "NO_COLOR=")

		var stdout bytes.Buffer

		cmd.Stdout = &stdout

		if err := cmd.Run(); err != nil {
			t.Fatalf("phpv ext list: %v", err)
		}

		if got := stdout.String(); got != "\n  EXTENSIONS  There is no extension to list\n" || strings.Contains(got, "\x1b") {
			t.Errorf("phpv ext list piped = %q, want its topic with no escape byte", got)
		}
	})
}

// launcher is the phpv binary under the name composer, with a phpv folder
// whose active PHP is the fake PHP, and whose composer.phar is a script
// that the fake runs.
type launcher struct {
	exe  string
	root string
}

// newLauncher builds phpv, links the binary as composer, and writes the
// phpv folder with lines as its composer.phar, or without a composer.phar
// when lines is empty. It links the binary and the fake PHP, and never
// copies them: a program that is written and run at once fails with "text
// file busy" on Linux.
func newLauncher(t *testing.T, lines ...string) launcher {
	t.Helper()

	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}

	dir := t.TempDir()
	bin := filepath.Join(dir, "phpv"+ext)

	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	exe := filepath.Join(dir, "composer"+ext)
	if err := os.Link(bin, exe); err != nil {
		t.Fatalf("link phpv as %s: %v", exe, err)
	}

	root := filepath.Join(dir, "phpv home")
	current := filepath.Join(root, "current")

	if err := os.MkdirAll(current, 0o750); err != nil {
		t.Fatal(err)
	}

	fake := phpexectest.Build(t)
	if err := os.Link(fake, filepath.Join(current, filepath.Base(fake))); err != nil {
		t.Fatalf("link the fake PHP as the active PHP: %v", err)
	}

	if len(lines) > 0 {
		writePhar(t, root, lines)
	}

	return launcher{exe: exe, root: root}
}

// writePhar writes lines as the composer.phar of the phpv folder root.
func writePhar(t *testing.T, root string, lines []string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Join(root, "composer"), 0o750); err != nil {
		t.Fatal(err)
	}

	phar := filepath.Join(root, "composer", "composer.phar")
	if err := os.WriteFile(phar, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// command returns the launcher with args, in the phpv folder and in
// English.
func (l launcher) command(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), l.exe, args...)
	cmd.Env = append(cmd.Environ(), "PHPV_HOME="+l.root, "PHPV_LANG=en")

	return cmd
}

func TestMain_LauncherRunsComposerPharAndReturnsItsExitCode(t *testing.T) {
	t.Parallel()

	l := newLauncher(t, "args", "stdin", "stderr Composer warns", "exit 3")
	args := []string{"require", "a b", `say "hi"`, "^%PATH%!x!", "--json", "--verbose", "--help"}

	var stdout, stderr bytes.Buffer

	cmd := l.command(t, args...)
	cmd.Stdin = strings.NewReader("an answer\n")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	exitErr, ok := errors.AsType[*exec.ExitError](cmd.Run())
	if !ok || exitErr.ExitCode() != 3 {
		t.Fatalf("composer %q error = %v, want exit code 3: the code of Composer", args, exitErr)
	}

	if want := strings.Join(args, "\n") + "\nan answer\n"; stdout.String() != want || stderr.String() != "Composer warns\n" {
		t.Errorf("composer %q printed stdout %q, stderr %q; want stdout %q, stderr %q: every argument as typed, and stdin", args, stdout.String(), stderr.String(), want, "Composer warns\n")
	}
}

func TestMain_LauncherReportsAMissingComposerPharAsPhpvDoes(t *testing.T) {
	t.Parallel()

	l := newLauncher(t)

	var stdout, stderr bytes.Buffer

	cmd := l.command(t, "--version")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	exitErr, ok := errors.AsType[*exec.ExitError](cmd.Run())
	if !ok || exitErr.ExitCode() != 1 {
		t.Fatalf("composer --version error = %v, want exit code 1", exitErr)
	}

	want := "\n  ERROR  Composer is not installed.\n\n  → Install it with phpv install composer\n"
	if stdout.Len() != 0 || stderr.String() != want {
		t.Errorf("composer --version printed stdout %q, stderr %q; want nothing, and %q", stdout.String(), stderr.String(), want)
	}
}

// TestMain_LauncherIgnoresCtrlCWhileComposerRuns sends SIGINT to the
// launcher alone, while Composer waits for a file: the launcher stays
// alive until Composer ends, and returns its exit code. Windows cannot send
// Ctrl+C to one process in a test.
func TestMain_LauncherIgnoresCtrlCWhileComposerRuns(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot send Ctrl+C to one process in a test")
	}

	release := filepath.Join(t.TempDir(), "release")
	cmd, lines := startLauncher(t, newLauncher(t, "stdout ready", "wait "+release, "stdout released", "exit 5"))

	// Composer prints its first line once it runs, which is after the
	// launcher holds the interrupt.
	if !lines.Scan() || lines.Text() != "ready" {
		t.Fatalf("the launcher printed %q, %v; want the first line of Composer", lines.Text(), lines.Err())
	}

	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatalf("send SIGINT to the launcher: %v", err)
	}

	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	var rest []string
	for lines.Scan() {
		rest = append(rest, lines.Text())
	}

	exitErr, ok := errors.AsType[*exec.ExitError](cmd.Wait())
	if !ok || exitErr.ExitCode() != 5 {
		t.Errorf("the launcher after SIGINT ended with %v, want exit code 5: it stayed alive until Composer ended", exitErr)
	}

	if diff := cmp.Diff([]string{"released"}, rest); diff != "" {
		t.Errorf("what the launcher printed after SIGINT (-want +got):\n%s", diff)
	}
}

// startLauncher starts the launcher l with no argument and returns it,
// with a scanner of what it prints on stdout.
func startLauncher(t *testing.T, l launcher) (*exec.Cmd, *bufio.Scanner) {
	t.Helper()

	cmd := l.command(t)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	if err := cmd.Start(); err != nil {
		t.Fatalf("start the launcher: %v", err)
	}

	return cmd, bufio.NewScanner(stdout)
}
