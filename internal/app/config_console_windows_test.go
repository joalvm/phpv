package app_test

import (
	"flag"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/app"
	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// The arguments that tell a test binary, started again in a PseudoConsole, that
// it is the phpv of the console test. See TestConsole_ChildProcess.
const consoleArg = "console"

// The sequences that a terminal gets to open and to close its alternate
// screen, where a full screen draws, so the shell keeps what it showed.
const (
	openAlternateScreen  = "\x1b[?1049h"
	closeAlternateScreen = "\x1b[?1049l"
)

// consoleChild returns the command that starts the test binary again as the
// phpv of the machine: the helper that TestConsole_ChildProcess is, with the
// folders and the servers of the machine in its arguments, and the throwaway key
// that stands for the user environment, so the diagnosis never reads the real one.
func consoleChild(t *testing.T, m machine, composerURL, userEnvKey string) *exec.Cmd {
	t.Helper()

	child := exec.Command(os.Args[0], "-test.run=^TestConsole_ChildProcess$", "--", consoleArg, m.root, m.project, m.downloadsURL, composerURL, userEnvKey)
	child.Env = append(os.Environ(), "GOCOVERDIR="+t.TempDir())
	child.Dir = m.project

	return child
}

func TestConsole_TheScreenGoesThroughItsFiveTabsAndLeavesWithQ(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	composerServer := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})

	// phpv alone, in a folder that is no project, opens on Versions.
	userEnv := platformtest.NewUserEnvKey(t)
	console := platformtest.StartInConsole(t, consoleChild(t, m, composerServer.URL, userEnv.Subkey), 80, 24)
	console.WaitFor("installed")

	console.Type("1")
	console.WaitFor("composer.lock")

	// The cursor starts on the global column, where gd is off: filter to it,
	// turn it on, and apply it with ctrl+s.
	console.Type("3")
	console.WaitFor("extension")
	console.Type("/gd\r ")
	console.WaitFor("saved")
	console.Type("\x13")
	console.WaitFor("Applied.")

	// The screen takes no key while it reads the layers again, and shows what the
	// global layer does with gd once it has.
	console.WaitFor("configuration.")

	console.Type("4")
	console.WaitFor("setting")

	console.Type("5")
	console.WaitFor("Terminal")

	console.Type("q")

	if got := console.ExitCode(); got != 0 {
		t.Errorf("phpv in a console ended with exit code %d after q, want 0", got)
	}

	written := console.Written()
	if opened, closed := strings.Count(written, openAlternateScreen), strings.Count(written, closeAlternateScreen); opened != 1 || closed != 1 {
		t.Errorf("the screen opened the alternate screen %d times and closed it %d times, want once each", opened, closed)
	}

	for _, minor := range []string{"8.4", "8.5"} {
		if ini := m.iniOf(t, minor); !strings.Contains(ini, "\nextension=php_gd.dll\n") {
			t.Errorf("the php.ini of %s after gd was turned on in the screen = %q, want gd on", minor, ini)
		}
	}
}

// TestConsole_ChildProcess is no test on its own: the test above starts a copy
// of the test binary as the phpv of a console, which runs phpv without
// arguments on the streams of its console, in the machine that its arguments
// name.
func TestConsole_ChildProcess(t *testing.T) {
	t.Parallel()

	args := flag.Args()
	if len(args) != 6 || args[0] != consoleArg {
		return
	}

	// The fakes of the machine stand for everything that the real process asks of
	// Windows, and the streams are the ones of the console.
	m := machine{root: args[1], project: args[2], downloadsURL: args[3], composerURL: args[4], userEnvKey: args[5], lang: "en", uninstallKey: noUninstallEntries, broadcast: func() error { return nil }}

	deps := m.deps([]string{})
	deps.Stdin, deps.Stdout, deps.Stderr = os.Stdin, os.Stdout, os.Stderr
	deps.StdinIsTerminal, deps.StdoutIsTerminal, deps.StderrIsTerminal = platform.IsTerminal(os.Stdin), platform.IsTerminal(os.Stdout), platform.IsTerminal(os.Stderr)
	deps.StdoutWidth = func() int { return platform.TerminalWidth(os.Stdout) }
	deps.StdoutColor = platform.EnableColor(os.Stdout)

	os.Exit(app.Run(deps))
}
