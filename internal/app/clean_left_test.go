package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

// plantCopy writes into the bin folder of m the file that another phpv is
// writing, as the copy of its launcher, a moment before it renames it. It
// returns the path of the file.
func plantCopy(t *testing.T, m machine) string {
	t.Helper()

	path := filepath.Join(m.root, "bin", ".tmp-composer.exe-K3LQ7A")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("create the bin folder: %v", err)
	}

	if err := os.WriteFile(path, []byte("being written"), 0o600); err != nil {
		t.Fatalf("write the copy of the launcher: %v", err)
	}

	return path
}

// assertDetailNaming fails unless stderr is the detail of --verbose, an empty
// line and indented lines, that names path. The detail breaks its lines at the
// spaces of the path, so it is read as one line.
func assertDetailNaming(t *testing.T, args []string, stderr, path string) {
	t.Helper()

	body, started := strings.CutPrefix(stderr, "\n  ")
	text, ended := strings.CutSuffix(body, "\n")

	// The first line is the one that "\n  " opened.
	for _, line := range strings.Split(text, "\n")[1:] {
		if !strings.HasPrefix(line, "  ") {
			ended = false
		}
	}

	if !started || !ended || !strings.Contains(strings.Join(strings.Fields(text), " "), path) {
		t.Errorf("phpv %v stderr = %q, want an empty line and indented lines that name %s", args, stderr, path)
	}
}

// assertStays fails unless the file at path is still there, which holds for
// a copy that another phpv has not renamed yet.
func assertStays(t *testing.T, path string) {
	t.Helper()

	if _, err := os.Stat(path); err != nil {
		t.Errorf("stat %s after the command: %v, want the copy kept for the phpv that writes it", path, err)
	}
}

func TestExt_ACopyInBinThatCleanLeavesShowsOnlyWithVerbose(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	copying := plantCopy(t, m)

	quiet := []string{"ext", "enable", "gd"}
	assertOutput(t, quiet, m.run(quiet...), printed("gd: on in the global layer\nphp.ini regenerated: 8.4, 8.5\n"))
	assertStays(t, copying)

	loud := []string{"ext", "disable", "gd", "--verbose"}
	got := m.run(loud...)

	if got.code != 0 || got.stdout != "gd: off in the global layer\nphp.ini regenerated: 8.4, 8.5\n" {
		t.Errorf("phpv %v = exit %d, stdout %q, want exit 0 and the same output as without the copy", loud, got.code, got.stdout)
	}

	assertDetailNaming(t, loud, got.stderr, copying)
	assertStays(t, copying)
}

func TestUse_ACopyInBinThatCleanLeavesShowsOnlyWithVerbose(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	copying := plantCopy(t, m)

	use := []string{"use", "8.5"}
	quiet := m.run(use...)

	assertOutput(t, use, quiet, printed(
		consoletest.Warning("No php.exe is in the PATH.")+consoletest.Next("Run phpv setup, then open a new terminal")+
			consoletest.Done("PHP 8.5.13 is the active version.")+consoletest.Detail("For every terminal, the IDE and Composer.")))

	loud := m.run("use", "8.5", "--verbose")
	if loud.code != 0 || loud.stdout != quiet.stdout {
		t.Errorf("phpv use 8.5 --verbose = %+v, want the output of phpv use 8.5, %+v, and a line more", loud, quiet)
	}

	assertDetailNaming(t, []string{"use", "8.5", "--verbose"}, loud.stderr, copying)
	assertStays(t, copying)
}

func TestComposerInstall_ACopyInBinThatCleanLeavesShowsOnlyWithVerbose(t *testing.T) {
	t.Parallel()

	quiet, _ := composerMachine(t)
	copying := plantCopy(t, quiet)

	install := []string{"composer", "install"}
	got := quiet.run(install...)
	assertShows(t, install, got, 0, "DONE Composer 2.11.4 installed.")

	if got.stderr != "" {
		t.Errorf("phpv composer install with a copy in bin printed %q on stderr, want nothing without --verbose", got.stderr)
	}

	assertStays(t, copying)

	loud, loudServer := composerMachine(t)
	copying = plantCopy(t, loud)

	verbose := []string{"composer", "install", "--verbose"}
	got = loud.run(verbose...)

	if got.code != 0 {
		t.Errorf("phpv %v = exit %d, want exit 0", verbose, got.code)
	}

	assertDetailNaming(t, verbose, got.stderr, copying)
	assertDetailNaming(t, verbose, got.stderr, "downloading "+loudServer.URL+"/download/2.11.4/composer.phar")

	assertStays(t, copying)
}

func TestConfig_ACopyInBinThatCleanLeavesWritesNothingOverTheScreen(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	copying := plantCopy(t, m)

	s := changeOneCell(t, m, "config", "--verbose")
	s.press("ctrl+s")
	s.waitFor("Applied. php.ini regenerated: 8.4, 8.5")

	if got := s.quit(); got.code != 0 || got.stderr != "" {
		t.Errorf("phpv config --verbose = exit %d, stderr %q, want exit 0 and nothing on stderr, where the screen draws", got.code, got.stderr)
	}

	assertStays(t, copying)
}
