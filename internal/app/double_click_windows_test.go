package app_test

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/app"
)

// The arguments that tell a test binary, started again, which helper it
// is. See TestDoubleClick_ParentProcess and TestDoubleClick_ChildProcess.
const (
	parentArg = "parent"
	childArg  = "child"
)

// doubleClickText is the start of what phpv prints when Windows starts it
// from explorer.exe, in English.
const doubleClickText = "phpv is a command-line tool, so it has no window of its own."

func TestDoubleClick_CopiesNothingWhileAnyOtherStartRefreshesTheLauncher(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		parent      string
		doubleClick bool
		launcher    string
		version     string
	}{
		{name: "explorer", parent: "explorer.exe", doubleClick: true, launcher: "old launcher", version: "v0.0.9"},
		{name: "terminal", parent: "terminal.exe", doubleClick: false, launcher: "the phpv binary that runs", version: "v0.1.0"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, map[string]string{"8.5": "8.5.13"})
			binary := staleLauncher(t, m, "v0.0.9")

			// The parent of the phpv that starts is a copy of the test
			// binary, named as the program that Windows runs a double
			// click from.
			parent := filepath.Join(t.TempDir(), tc.parent)
			copyProgram(t, parent)

			process := exec.CommandContext(t.Context(), parent, "-test.run=^TestDoubleClick_ParentProcess$", "--", parentArg, m.root, binary)
			process.Dir = t.TempDir()
			process.Env = append(os.Environ(), "GOCOVERDIR="+t.TempDir())

			output, err := process.CombinedOutput()
			if err != nil {
				t.Fatalf("run the parent %s: %v\n%s", tc.parent, err, output)
			}

			if want := fmt.Sprintf("double click: %t", tc.doubleClick); !strings.Contains(string(output), want) {
				t.Fatalf("the phpv started by %s says %q, want a line %q", tc.parent, output, want)
			}

			assertLauncherState(t, m, tc.launcher, tc.version)
		})
	}
}

// TestDoubleClick_ParentProcess is no test on its own: the test above
// starts a copy of the test binary as the parent of a phpv, which reports
// whether that phpv explained a double click.
func TestDoubleClick_ParentProcess(t *testing.T) {
	t.Parallel()

	args := flag.Args()
	if len(args) != 3 || args[0] != parentArg {
		return
	}

	child := exec.Command(os.Args[0], "-test.run=^TestDoubleClick_ChildProcess$", "--", childArg, args[1], args[2])
	child.Env = append(os.Environ(), "GOCOVERDIR="+t.TempDir())

	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatalf("pipe the output of the phpv: %v", err)
	}

	if err := child.Start(); err != nil {
		t.Fatalf("start the phpv: %v", err)
	}

	// The phpv that explains a double click shows its text for five seconds
	// and ends; killing it once the text is out keeps the test short, and
	// the timer keeps a phpv that never answers from holding the test.
	stop := time.AfterFunc(time.Minute, func() { _ = child.Process.Kill() })
	defer stop.Stop()

	explained := false

	for scanner := bufio.NewScanner(stdout); scanner.Scan() && !explained; {
		explained = strings.Contains(scanner.Text(), doubleClickText)
	}

	_ = child.Process.Kill()
	_ = child.Wait()

	fmt.Printf("double click: %t\n", explained)
}

// TestDoubleClick_ChildProcess is no test on its own: it runs phpv without
// arguments, as a double click on phpv.exe does, in the folder and from the
// binary that its arguments name.
func TestDoubleClick_ChildProcess(t *testing.T) {
	t.Parallel()

	args := flag.Args()
	if len(args) != 3 || args[0] != childArg {
		return
	}

	env := map[string]string{"PHPV_HOME": args[1], "PHPV_LANG": "en"}

	os.Exit(app.Run(app.Deps{
		Args:               []string{},
		Stdout:             os.Stdout,
		Stderr:             os.Stderr,
		Getenv:             func(name string) string { return env[name] },
		ExplainDoubleClick: true,
		Executable:         args[2],
		Version:            "v0.1.0",
	}))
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
