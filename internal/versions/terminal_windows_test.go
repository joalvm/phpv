package versions

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// openTerminal starts cmd.exe with its current folder at dir, as a user
// with a terminal open there, and returns once it runs. Windows then
// refuses to rename or delete dir. The terminal ends with the test.
func openTerminal(t *testing.T, dir string) {
	t.Helper()

	program, err := exec.LookPath("cmd.exe")
	if err != nil {
		t.Fatalf("find cmd.exe: %v", err)
	}

	startTerminal(t, program, dir)
}

// runFrom copies cmd.exe to program, like the php.exe of a version, and
// starts it there, with its current folder elsewhere, like a php -S that
// still runs. Windows then refuses to delete program. It ends with the
// test.
func runFrom(t *testing.T, program string) {
	t.Helper()

	system, err := exec.LookPath("cmd.exe")
	if err != nil {
		t.Fatalf("find cmd.exe: %v", err)
	}

	content, err := os.ReadFile(system)
	if err != nil {
		t.Fatal(err)
	}

	// The php.exe of a version is a link to the fake PHP, which every test
	// shares: write a file of its own, never into the link.
	if err := os.Remove(program); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}

	if err := os.WriteFile(program, content, 0o700); err != nil {
		t.Fatal(err)
	}

	startTerminal(t, program, t.TempDir())
}

// startTerminal starts program, a cmd.exe, in dir, and waits until it
// says that it runs. It reads its input until it is killed, when the test
// ends.
func startTerminal(t *testing.T, program, dir string) {
	t.Helper()

	terminal := exec.CommandContext(t.Context(), program, "/d", "/q", "/k", "echo ready")
	terminal.Dir = dir

	if _, err := terminal.StdinPipe(); err != nil {
		t.Fatal(err)
	}

	stdout, err := terminal.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	if err := terminal.Start(); err != nil {
		t.Fatalf("start %s in %s: %v", filepath.Base(program), dir, err)
	}

	t.Cleanup(func() {
		_ = terminal.Process.Kill()
		_ = terminal.Wait()
	})

	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || strings.TrimSpace(line) != "ready" {
		t.Fatalf("%s in %s said %q, %v, want ready", filepath.Base(program), dir, line, err)
	}
}
