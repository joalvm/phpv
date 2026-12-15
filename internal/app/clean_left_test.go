package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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

// assertOneLineNaming fails unless stderr is one line that starts like a
// line of --verbose and names path.
func assertOneLineNaming(t *testing.T, args []string, stderr, path string) {
	t.Helper()

	line, found := strings.CutSuffix(stderr, "\n")
	if !found || strings.Contains(line, "\n") || !strings.HasPrefix(line, "phpv: ") || !strings.Contains(line, path) {
		t.Errorf("phpv %v stderr = %q, want one line that starts with %q and names %s", args, stderr, "phpv: ", path)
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

	assertOneLineNaming(t, loud, got.stderr, copying)
	assertStays(t, copying)
}

func TestUse_ACopyInBinThatCleanLeavesShowsOnlyWithVerbose(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	copying := plantCopy(t, m)

	use := []string{"use", "8.5"}
	quiet := m.run(use...)

	if quiet.code != 0 || quiet.stderr != "No php.exe is in the PATH. Run phpv setup, then open a new terminal.\n" {
		t.Errorf("phpv %v = exit %d, stderr %q, want exit 0 and the warning of the PATH alone", use, quiet.code, quiet.stderr)
	}

	loud := m.run("use", "8.5", "--verbose")
	if loud.code != 0 || loud.stdout != quiet.stdout || !strings.HasSuffix(loud.stderr, quiet.stderr) {
		t.Errorf("phpv use 8.5 --verbose = %+v, want the output of phpv use 8.5, %+v, and a line more", loud, quiet)
	}

	assertOneLineNaming(t, []string{"use", "8.5", "--verbose"}, strings.TrimSuffix(loud.stderr, quiet.stderr), copying)
	assertStays(t, copying)
}

func TestComposerInstall_ACopyInBinThatCleanLeavesShowsOnlyWithVerbose(t *testing.T) {
	t.Parallel()

	quiet, server := composerMachine(t)
	copying := plantCopy(t, quiet)
	file := server.URL + "/download/2.11.4/composer.phar"

	install := []string{"composer", "install"}
	assertOutput(t, install, quiet.run(install...),
		run{stdout: "Installed Composer 2.11.4 in " + quiet.pharPath() + ".\n", stderr: "Downloading " + file + ".\n"})
	assertStays(t, copying)

	loud, _ := composerMachine(t)
	copying = plantCopy(t, loud)

	verbose := []string{"composer", "install", "--verbose"}
	got := loud.run(verbose...)

	if got.code != 0 || !strings.Contains(got.stderr, "phpv: ") || !strings.Contains(got.stderr, copying) {
		t.Errorf("phpv %v = exit %d, stderr %q, want exit 0 and a line that names %s", verbose, got.code, got.stderr, copying)
	}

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
