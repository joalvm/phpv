package app_test

import (
	"bufio"
	"os/exec"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

// openTerminal starts cmd.exe with its current folder at dir, as a user
// with a terminal open there, and returns once it runs. Windows then
// refuses to rename or delete dir. The terminal ends with the test.
func openTerminal(t *testing.T, dir string) {
	t.Helper()

	terminal := exec.CommandContext(t.Context(), "cmd.exe", "/d", "/q", "/k", "echo ready")
	terminal.Dir = dir

	if _, err := terminal.StdinPipe(); err != nil {
		t.Fatal(err)
	}

	stdout, err := terminal.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	if err := terminal.Start(); err != nil {
		t.Fatalf("start cmd.exe in %s: %v", dir, err)
	}

	t.Cleanup(func() {
		_ = terminal.Process.Kill()
		_ = terminal.Wait()
	})

	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || strings.TrimSpace(line) != "ready" {
		t.Fatalf("cmd.exe in %s said %q, %v, want ready", dir, line, err)
	}
}

func TestUpdate_KeepsAVersionThatATerminalHoldsAndEndsWithOne(t *testing.T) {
	t.Parallel()

	m, server, builds := outdatedMachine(t)
	openTerminal(t, m.version("8.5"))

	update := []string{"update"}
	assertOutput(t, update, m.run(update...), run{
		stdout: "Updated PHP 8.4 from 8.4.15 to 8.4.16.\nPHP 8.5 keeps 8.5.12, because a terminal or a program works in " + m.version("8.5") +
			". Close it, then run phpv update 8.5 again.\n",
		stderr: "Downloading " + server.URL + builds[0].Path() + ".\nDownloading " + server.URL + builds[1].Path() + ".\n",
		code:   1,
	})

	assertJSON(t, m, update, 1, map[string]any{
		"versions": []any{
			map[string]any{"minor": "8.4", "from": "8.4.16", "to": "8.4.16", "status": "current", "reason": "", "error": nil, "notices": []any{}, "aside_later": "", "source": ""},
			map[string]any{"minor": "8.5", "from": "8.5.12", "to": "8.5.13", "status": "kept", "reason": "version_in_use", "error": nil, "notices": []any{}, "aside_later": "",
				"source": server.URL + builds[1].Path()},
		},
		"vc_runtime": servedRuntime(),
		"composer":   map[string]any{"outcome": "absent", "from": "", "to": ""},
	})

	assertOutput(t, []string{"current"}, m.run("current"), printed("8.5.12\n"))
}

func TestUninstall_RefusesAVersionThatATerminalHolds(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	m.activate(t, "8.5")
	openTerminal(t, m.version("8.4"))

	uninstall := []string{"uninstall", "8.4"}
	assertOutput(t, uninstall, m.run(uninstall...), failed(1, consoletest.ErrorBlock("PHP 8.4 is in use, so Windows does not let phpv move its folder", "Close the terminals and programs open in "+consoletest.Piece(m.version("8.4"))+", then run the command again")))
	assertJSON(t, m, uninstall, 1, errorJSON("version_in_use", "PHP 8.4 is in use, so Windows does not let phpv move its folder",
		"Close the terminals and programs open in "+m.version("8.4")+", then run the command again"))
	assertOutput(t, []string{"list"}, m.run("list"), printed("  8.4  8.4.16\n* 8.5  8.5.13\n"))
}
