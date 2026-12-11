package platform

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// editorHelperArg asks the test binary, started again, to behave as a text
// editor. The word after it chooses how.
const editorHelperArg = "editor-helper"

// editorWait bounds a wait for a program that a test started: it runs out
// only when the program never does what the test expects, which fails the
// test.
const editorWait = 30 * time.Second

// TestEditor_HelperProcess is no test on its own: the tests of Editor start
// the test binary again to run it as a text editor, or as any program an
// editor can be. The words after editorHelperArg are the mode, the folder
// for its coverage, and the arguments of the mode.
func TestEditor_HelperProcess(t *testing.T) {
	t.Parallel()

	args := flag.Args()
	if len(args) < 3 || args[0] != editorHelperArg {
		return
	}

	if err := platformtest.OwnCoverage(args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	os.Exit(runEditorHelper(args[1], args[3:]))
}

// runEditorHelper behaves as the program of a mode, and returns its exit
// code. record writes its own arguments, from the second one, to the file
// that the first names. say prints what it reads from stdin. exit fails.
// wait marks that it started in the folder it gets, waits until that
// folder holds a file release, and marks that it is done.
func runEditorHelper(mode string, args []string) int {
	switch mode {
	case "record":
		return editorStep(os.WriteFile(args[0], []byte(strings.Join(args[1:], "\n")), 0o600))
	case "say":
		input, _ := io.ReadAll(os.Stdin)
		_, _ = fmt.Fprint(os.Stdout, "out:", string(input))
		_, _ = fmt.Fprint(os.Stderr, "err:", string(input))

		return 0
	case "wait":
		return editorStep(holdUntilReleased(args[0]))
	}

	return 1
}

// editorStep returns the exit code of a step that gave err.
func editorStep(err error) int {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 2
	}

	return 0
}

// holdUntilReleased marks that the program started in dir, waits until dir
// holds a file release, and marks that the program is done.
func holdUntilReleased(dir string) error {
	if err := os.WriteFile(filepath.Join(dir, "started"), nil, 0o600); err != nil {
		return err
	}

	if !waitForFile(filepath.Join(dir, "release")) {
		return errors.New("nobody released the program")
	}

	return os.WriteFile(filepath.Join(dir, "done"), nil, 0o600)
}

// waitForFile waits until the file at path exists, and reports whether it
// does before editorWait ends.
func waitForFile(path string) bool {
	deadline := time.Now().Add(editorWait)

	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return true
		}

		time.Sleep(10 * time.Millisecond)
	}

	return false
}

// helperCommand returns the command line, as EDITOR holds it, of the test
// binary run as the program of mode, with args after it. A word with a
// space goes in double quotes, which only Windows reads. The program gets a
// coverage folder of its own: see platformtest.OwnCoverage.
func helperCommand(t *testing.T, exe, mode string, args ...string) string {
	t.Helper()

	words := append([]string{exe, "-test.run=^TestEditor_HelperProcess$", "--", editorHelperArg, mode, t.TempDir()}, args...)

	for i, word := range words {
		if strings.Contains(word, " ") {
			words[i] = `"` + word + `"`
		}
	}

	return strings.Join(words, " ")
}

// testBinary returns the path of the running test binary.
func testBinary(t *testing.T) string {
	t.Helper()

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("find the test binary: %v", err)
	}

	return exe
}

func TestEditor_Waits(t *testing.T) {
	t.Parallel()

	tests := []struct {
		command string
		want    bool
	}{
		{command: "code --wait", want: true},
		{command: "vim", want: true},
		{command: "", want: false},
		{command: "  \t", want: false},
	}

	for _, tc := range tests {
		if got := (Editor{Command: tc.command}).Waits(); got != tc.want {
			t.Errorf("Editor{Command: %q}.Waits() = %v, want %v", tc.command, got, tc.want)
		}
	}
}

func TestEditor_OpenRunsTheProgramWithItsArgumentsAndTheFileLast(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	out := filepath.Join(dir, "recorded.txt")
	file := filepath.Join(dir, "global.toml")

	editor := Editor{Command: helperCommand(t, testBinary(t), "record", out, "--wait", "second")}

	if err := editor.Open(t.Context(), file); err != nil {
		t.Fatalf("Open(%q) error = %v", file, err)
	}

	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read what the program recorded: %v", err)
	}

	want := "--wait\nsecond\n" + file
	if diff := cmp.Diff(want, string(got)); diff != "" {
		t.Errorf("the arguments of the program (-want +got):\n%s", diff)
	}
}

func TestEditor_OpenGivesTheProgramTheStreams(t *testing.T) {
	t.Parallel()

	input := filepath.Join(t.TempDir(), "input.txt")
	if err := os.WriteFile(input, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	stdin, err := os.Open(input)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = stdin.Close() })

	var stdout, stderr bytes.Buffer

	editor := Editor{
		Command: helperCommand(t, testBinary(t), "say"),
		Stdin:   stdin,
		Stdout:  &stdout,
		Stderr:  &stderr,
	}

	if err := editor.Open(t.Context(), filepath.Join(t.TempDir(), "global.toml")); err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	if stdout.String() != "out:hello" || stderr.String() != "err:hello" {
		t.Errorf("Open() streams = stdout %q, stderr %q, want %q and %q", stdout.String(), stderr.String(), "out:hello", "err:hello")
	}
}

func TestEditor_OpenLeavesTheInputThatIsNoFileToPhpv(t *testing.T) {
	t.Parallel()

	typed := strings.NewReader("y\n")

	var stdout bytes.Buffer

	editor := Editor{Command: helperCommand(t, testBinary(t), "say"), Stdin: typed, Stdout: &stdout}

	if err := editor.Open(t.Context(), filepath.Join(t.TempDir(), "global.toml")); err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	if stdout.String() != "out:" || typed.Len() != 2 {
		t.Errorf("Open() with a reader that is no file: the program read %q and %d bytes are left, want it to read nothing and leave 2", stdout.String(), typed.Len())
	}
}

func TestEditor_OpenReportsAProgramThatExitsWithAnError(t *testing.T) {
	t.Parallel()

	exe := testBinary(t)
	editor := Editor{Command: helperCommand(t, exe, "exit")}

	err := editor.Open(t.Context(), filepath.Join(t.TempDir(), "global.toml"))

	failure, ok := errors.AsType[*EditorError](err)
	if !ok || failure.Program != exe {
		t.Fatalf("Open() error = %v, want an *EditorError for %s", err, exe)
	}

	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok || exit.ExitCode() != 1 {
		t.Errorf("Open() error = %v, want one that wraps an exit with code 1", err)
	}
}

func TestEditor_OpenReportsAProgramThatDoesNotStart(t *testing.T) {
	t.Parallel()

	program := filepath.Join(t.TempDir(), "no-such-editor")
	editor := Editor{Command: helperCommand(t, program, "record")}

	err := editor.Open(t.Context(), filepath.Join(t.TempDir(), "global.toml"))

	failure, ok := errors.AsType[*EditorError](err)
	if !ok || failure.Program != program {
		t.Errorf("Open() error = %v, want an *EditorError for %s", err, program)
	}

	if !errors.Is(err, failure.Err) || !strings.Contains(failure.Error(), program) {
		t.Errorf("Open() error = %q, want its text to name %s and wrap its cause", failure, program)
	}
}

func TestEditor_OpenReportsACommandThatNamesNoProgram(t *testing.T) {
	t.Parallel()

	err := Editor{Command: `""`}.Open(t.Context(), "global.toml")

	if _, ok := errors.AsType[*EditorError](err); !ok {
		t.Errorf("Open() with an EDITOR of an empty program error = %v, want an *EditorError", err)
	}
}

func TestStartWithoutWaiting_ReturnsBeforeTheProgramEnds(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// The program is let go, so it may still run when the test ends: no
	// folder of the test can hold its coverage, and it writes none.
	err := startWithoutWaiting(t.Context(), testBinary(t),
		"-test.run=^TestEditor_HelperProcess$", "--", editorHelperArg, "wait", "", dir)
	if err != nil {
		t.Fatalf("startWithoutWaiting() error = %v", err)
	}

	if !waitForFile(filepath.Join(dir, "started")) {
		t.Fatalf("the program never started")
	}

	if _, err := os.Stat(filepath.Join(dir, "done")); err == nil {
		t.Fatalf("startWithoutWaiting() returned after the program ended, want it to return at once")
	}

	if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0o600); err != nil {
		t.Fatalf("release the program: %v", err)
	}

	if !waitForFile(filepath.Join(dir, "done")) {
		t.Errorf("the program let go never ran to its end")
	}
}

func TestStartWithoutWaiting_ReportsAProgramThatDoesNotStart(t *testing.T) {
	t.Parallel()

	program := filepath.Join(t.TempDir(), "no-such-editor")

	err := startWithoutWaiting(t.Context(), program, "global.toml")

	if failure, ok := errors.AsType[*EditorError](err); !ok || failure.Program != program {
		t.Errorf("startWithoutWaiting(%q) error = %v, want an *EditorError for it", program, err)
	}
}
