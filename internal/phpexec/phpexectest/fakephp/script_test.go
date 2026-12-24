package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// writeScript writes lines into a new script file, the way the
// composer.phar of a test is written, and returns its path.
func writeScript(t *testing.T, lines ...string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "composer.phar")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	return path
}

// phpScript runs the fake on args in proc, a folder of its own when proc
// names none, and returns what it printed on stdout and on stderr, and its
// exit code.
func phpScript(t *testing.T, proc process, args ...string) (string, string, int) {
	t.Helper()

	if proc.dir == "" {
		proc.dir = t.TempDir()
	}

	var stdout, stderr strings.Builder

	code := run(args, proc, &stdout, &stderr)

	return stdout.String(), stderr.String(), code
}

func TestRun_ScriptPrintsLinesOnStdoutAndStderr(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "stdout Composer version 2.11.4 2026-12-10", "stderr a warning", "stdout a second line")

	stdout, stderr, code := phpScript(t, process{}, "-n", script)

	if want := "Composer version 2.11.4 2026-12-10\na second line\n"; stdout != want || stderr != "a warning\n" || code != 0 {
		t.Errorf("php -n %s = %q, stderr %q, exit %d; want %q, %q, exit 0", script, stdout, stderr, code, want, "a warning\n")
	}
}

func TestRun_ScriptKeepsTheIndentOfAQuotedLine(t *testing.T) {
	t.Parallel()

	script := writeScript(t, `quoted "    - a cause\t "`)

	stdout, stderr, code := phpScript(t, process{}, "-n", script)

	if want := "    - a cause\t \n"; stdout != "" || stderr != want || code != 0 {
		t.Errorf("php -n %s = %q, stderr %q, exit %d; want %q on stderr, exit 0", script, stdout, stderr, code, want)
	}
}

func TestRun_ScriptSkipsBlankLinesCommentsAndTheShebang(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "#!/usr/bin/env php", "", "# a comment", "   ", "stdout kept", "  stdout   with spaces  ")

	stdout, stderr, code := phpScript(t, process{}, "-n", script)

	if want := "kept\nwith spaces\n"; stdout != want || stderr != "" || code != 0 {
		t.Errorf("php -n %s = %q, stderr %q, exit %d; want %q, no stderr, exit 0", script, stdout, stderr, code, want)
	}
}

func TestRun_ScriptGetsEveryArgumentAfterItsFileEvenOneThatLooksLikeAnOption(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "args")

	stdout, stderr, code := phpScript(t, process{}, "-n", script, "--version", "-n", "a b", "")

	if want := "--version\n-n\na b\n\n"; stdout != want || stderr != "" || code != 0 {
		t.Errorf("php -n %s --version -n 'a b' '' = %q, stderr %q, exit %d; want each argument on a line: %q", script, stdout, stderr, code, want)
	}

	stdout, _, _ = phpScript(t, process{}, "-n", script)
	if stdout != "" {
		t.Errorf("php -n %s with no argument printed %q, want nothing", script, stdout)
	}
}

func TestRun_ScriptTakesTheOptionsBeforeItsFile(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "setting memory_limit", "setting date.timezone")
	ini := writeIni(t, "memory_limit = 256M")

	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "with_an_ini", args: []string{"-c", ini, script}, want: "256M\nUTC\n"},
		{name: "without_an_ini", args: []string{"-n", script}, want: "128M\nUTC\n"},
		{name: "with_an_override", args: []string{"-n", "-d", "date.timezone=Europe/Madrid", script}, want: "128M\nEurope/Madrid\n"},
		{name: "an_ini_and_an_override_after_it", args: []string{"-c", ini, "-d", "memory_limit=512M", script}, want: "512M\nUTC\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			stdout, stderr, code := phpScript(t, process{}, tc.args...)
			if stdout != tc.want || stderr != "" || code != 0 {
				t.Errorf("php %q = %q, stderr %q, exit %d; want %q, no stderr, exit 0", tc.args, stdout, stderr, code, tc.want)
			}
		})
	}
}

func TestRun_ScriptSeesTheEnvironmentOfItsProcess(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "env PHPRC", "env EMPTY", "env LANG")
	env := func(name string) (string, bool) {
		value, found := map[string]string{"PHPRC": `C:\php`, "EMPTY": ""}[name]

		return value, found
	}

	stdout, stderr, code := phpScript(t, process{env: env}, "-n", script)

	want := "PHPRC=C:\\php\nEMPTY=\nLANG is not set\n"
	if stdout != want || stderr != "" || code != 0 {
		t.Errorf("php -n %s = %q, stderr %q, exit %d; want %q, no stderr, exit 0", script, stdout, stderr, code, want)
	}

	if stdout, _, _ := phpScript(t, process{}, "-n", script); !strings.HasPrefix(stdout, "PHPRC is not set\n") {
		t.Errorf("php -n %s in a process with no environment printed %q, want every variable unset", script, stdout)
	}
}

func TestRun_ScriptCopiesItsStdinToStdout(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "stdout before", "stdin", "stdout after")

	tests := []struct {
		name  string
		stdin io.Reader
		want  string
	}{
		{name: "typed_text", stdin: strings.NewReader("y\nline two"), want: "before\ny\nline twoafter\n"},
		{name: "nothing_typed", stdin: strings.NewReader(""), want: "before\nafter\n"},
		{name: "no_stdin", stdin: nil, want: "before\nafter\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			stdout, stderr, code := phpScript(t, process{stdin: tc.stdin}, "-n", script)
			if stdout != tc.want || stderr != "" || code != 0 {
				t.Errorf("php -n %s = %q, stderr %q, exit %d; want %q, no stderr, exit 0", script, stdout, stderr, code, tc.want)
			}
		})
	}
}

func TestRun_ScriptExitsWithItsCodeAndRunsNoMoreLines(t *testing.T) {
	t.Parallel()

	for _, want := range []int{0, 1, 7, 255} {
		t.Run("exit_"+strconv.Itoa(want), func(t *testing.T) {
			t.Parallel()

			script := writeScript(t, "stdout before", "stderr the reason", "exit "+strconv.Itoa(want), "stdout never")

			stdout, stderr, code := phpScript(t, process{}, "-n", script)
			if stdout != "before\n" || stderr != "the reason\n" || code != want {
				t.Errorf("php -n %s = %q, stderr %q, exit %d; want %q, %q, exit %d", script, stdout, stderr, code, "before\n", "the reason\n", want)
			}
		})
	}
}

func TestRun_ScriptTheFakeCannotReadIsAFatalError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		lines  []string
		stdout string
		stderr string
	}{
		{
			name: "unknown_directive", lines: []string{"stdout kept", "shout loud"}, stdout: "kept\n",
			stderr: "fakephp: line 2: unknown directive \"shout\"\n",
		},
		{
			name: "exit_without_a_number", lines: []string{"exit soon"},
			stderr: "fakephp: line 1: exit needs a number, not \"soon\"\n",
		},
		{
			name: "a_line_of_a_real_phar", lines: []string{"<?php", "echo 1;"},
			stderr: "fakephp: line 1: unknown directive \"<?php\"\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			script := writeScript(t, tc.lines...)

			stdout, stderr, code := phpScript(t, process{}, "-n", script)
			if stdout != tc.stdout || stderr != tc.stderr || code != 255 {
				t.Errorf("php -n %s = %q, stderr %q, exit %d; want %q, %q, exit 255", script, stdout, stderr, code, tc.stdout, tc.stderr)
			}
		})
	}
}

func TestRun_ScriptThatIsMissingExitsWithOne(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "missing.phar")

	stdout, stderr, code := phpScript(t, process{}, "-n", path)
	if want := "Could not open input file: " + path + "\n"; stdout != "" || stderr != want || code != 1 {
		t.Errorf("php -n %s = %q, stderr %q, exit %d; want no output, %q, exit 1", path, stdout, stderr, code, want)
	}
}

func TestRun_ScriptStartsAsPHPStartsBeforeItsFirstLine(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	ini := writeIni(t, "extension_dir = "+dir, "extension = gd")
	script := writeScript(t, "stdout the script runs")

	stdout, stderr, code := phpScript(t, process{}, "-c", ini, "-d", "display_errors=stderr", script)

	if want := "the script runs\n"; stdout != want || code != 0 || !strings.Contains(stderr, unableToLoad(dir, "gd")) {
		t.Errorf("php -c %s %s = %q, stderr %q, exit %d; want %q, the startup warning for gd on stderr, exit 0", ini, script, stdout, stderr, code, want)
	}
}

func TestRun_ScriptWaitsUntilItsFileExists(t *testing.T) {
	t.Parallel()

	gate := filepath.Join(t.TempDir(), "gate")
	script := writeScript(t, "stdout ready", "wait "+gate, "stdout released", "exit 4")

	stdout := newSignal("ready\n")
	done := make(chan int)

	go func() {
		var stderr strings.Builder

		done <- run([]string{"-n", script}, process{dir: t.TempDir()}, stdout, &stderr)
	}()

	select {
	case <-stdout.seen:
	case <-time.After(10 * time.Second):
		t.Fatal("the script printed no ready line")
	}

	select {
	case code := <-done:
		t.Fatalf("the script ended with exit %d before %s existed, want it waiting", code, gate)
	default:
	}

	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	select {
	case code := <-done:
		if want := "ready\nreleased\n"; stdout.text() != want || code != 4 {
			t.Errorf("php -n %s = %q, exit %d; want %q, exit 4", script, stdout.text(), code, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("the script still waits after %s exists", gate)
	}
}

func TestRun_ScriptDoesNotWaitForAFileThatIsThere(t *testing.T) {
	t.Parallel()

	gate := filepath.Join(t.TempDir(), "gate")
	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	script := writeScript(t, "wait "+gate, "stdout through")

	stdout, stderr, code := phpScript(t, process{}, "-n", script)
	if stdout != "through\n" || stderr != "" || code != 0 {
		t.Errorf("php -n %s = %q, stderr %q, exit %d; want %q, no stderr, exit 0", script, stdout, stderr, code, "through\n")
	}
}

func TestRun_ScriptGivesUpWaitingForAFileThatNeverComes(t *testing.T) {
	t.Parallel()

	gate := filepath.Join(t.TempDir(), "gate")
	script := writeScript(t, "wait "+gate, "stdout never")

	stdout, stderr, code := phpScript(t, process{patience: 20 * time.Millisecond}, "-n", script)

	if want := "fakephp: line 1: gave up waiting for " + gate + "\n"; stdout != "" || stderr != want || code != 1 {
		t.Errorf("php -n %s = %q, stderr %q, exit %d; want no output, %q, exit 1", script, stdout, stderr, code, want)
	}
}

func TestRun_ScriptExitsWithOneWhenAStreamFails(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "stdout one", "stdout two")

	var out strings.Builder

	if code := run([]string{"-n", script}, process{}, broken{}, &out); code != 1 {
		t.Errorf("run of a script with a broken stdout = exit %d, want 1", code)
	}

	errScript := writeScript(t, "stderr one")
	if code := run([]string{"-n", errScript}, process{}, &out, broken{}); code != 1 {
		t.Errorf("run of a script with a broken stderr = exit %d, want 1", code)
	}

	stdinScript := writeScript(t, "stdin")
	if code := run([]string{"-n", stdinScript}, process{stdin: failing{}}, &out, &out); code != 1 {
		t.Errorf("run of a script whose stdin fails = exit %d, want 1", code)
	}
}

// failing is a stream that fails every read.
type failing struct{}

func (failing) Read([]byte) (int, error) {
	return 0, errors.New("the stream is closed")
}

func TestRun_ScriptBadUsage(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "stdout never")

	tests := []struct {
		name string
		args []string
	}{
		{name: "script_and_modules", args: []string{"-n", "-m", script}},
		{name: "script_and_code", args: []string{"-n", "-r", "echo 1;", script}},
		{name: "unknown_option_before_the_script", args: []string{"-n", "-x", script}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			stdout, stderr, code := phpScript(t, process{}, tc.args...)
			if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "fakephp: ") {
				t.Errorf("php %q = %q, stderr %q, exit %d; want no output, a fakephp error, exit 1", tc.args, stdout, stderr, code)
			}
		})
	}
}

// signal is a stream that records what is written to it and closes seen
// once the text mark has been written, so a test knows the fake got that
// far without sleeping.
type signal struct {
	mu   sync.Mutex
	got  strings.Builder
	mark string
	seen chan struct{}
	once sync.Once
}

// newSignal returns a stream that closes seen when mark has been written.
func newSignal(mark string) *signal {
	return &signal{mark: mark, seen: make(chan struct{})}
}

func (s *signal) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	n, err := s.got.Write(p)
	if strings.Contains(s.got.String(), s.mark) {
		s.once.Do(func() { close(s.seen) })
	}

	return n, err
}

// text returns what was written so far.
func (s *signal) text() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.got.String()
}
