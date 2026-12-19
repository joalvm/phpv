package app_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestSetup_OverAStaleLauncherCopiesItAndReportsIt(t *testing.T) {
	t.Parallel()

	m, _, _ := setupMachine(t)
	staleLauncher(t, m, "v0.0.9")

	got := m.run("setup", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv setup --json over a stale launcher = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	var document struct {
		Launcher struct {
			Copied bool `json:"copied"`
		} `json:"launcher"`
	}

	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("decode the document of phpv setup --json %q: %v", got.stdout, err)
	}

	// The launcher refresh that runs before other commands would bring the
	// launcher up to date first, and setup would find nothing to copy.
	if !document.Launcher.Copied {
		t.Errorf("phpv setup --json over a stale launcher says copied: false, want true: %s", got.stdout)
	}

	assertLauncherState(t, m, "the phpv binary that runs", "v0.1.0")
}

func TestSetup_AStaleLauncherInUseIsNotRefreshedBeforeSetupFailsOnIt(t *testing.T) {
	t.Parallel()

	m, _, _ := setupMachine(t)
	staleLauncher(t, m, "v0.0.9")
	platformtest.HoldOpen(t, filepath.Join(m.root, "bin", "composer.exe"))

	got := m.run("setup", "--verbose")

	// A refresh that fails leaves this line on stderr, and the wait of a
	// busy launcher is spent twice: once by it, once by setup.
	if strings.Contains(got.stderr, "could not refresh the launcher") {
		t.Errorf("phpv setup --verbose with the launcher in use ran the refresh before the command, stderr:\n%s", got.stderr)
	}

	if got.code != 1 || !strings.Contains(got.stderr, "composer.exe") {
		t.Errorf("phpv setup --verbose with the launcher in use = exit %d, stderr %q, want exit 1 and the launcher named", got.code, got.stderr)
	}

	assertLauncherState(t, m, "old launcher", "v0.0.9")
}

func TestSetup_WithoutComposerCopiesNoLauncherAndPrintsNoLineOfIt(t *testing.T) {
	t.Parallel()

	m, _, _ := setupMachine(t)
	if err := os.Remove(m.pharPath()); err != nil {
		t.Fatal(err)
	}

	printed := m.run("setup")
	if printed.code != 0 || printed.stderr != "" || strings.Contains(printed.stdout, "launcher") {
		t.Errorf("phpv setup without composer.phar = exit %d, stderr %q, stdout %q, want exit 0 and no line of the launcher", printed.code, printed.stderr, printed.stdout)
	}

	if _, err := os.Stat(filepath.Join(m.root, "bin", "composer.exe")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stat of bin\\composer.exe after phpv setup without composer.phar = %v, want none", err)
	}

	again := m.run("setup", "--json")
	if again.code != 0 || again.stderr != "" {
		t.Fatalf("phpv setup --json without composer.phar = exit %d, stderr %q, want exit 0 and nothing on stderr", again.code, again.stderr)
	}

	assertLauncherDocument(t, again.stdout, launcherSaid{Skipped: true})
}

func TestSetup_WithComposerCopiesTheLauncherAsBefore(t *testing.T) {
	t.Parallel()

	m, _, _ := setupMachine(t)

	got := m.run("setup", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv setup --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertLauncherDocument(t, got.stdout, launcherSaid{Copied: true})
	assertLauncherState(t, m, "the phpv binary that runs", "v0.1.0")
}

// launcherSaid is what the document of phpv setup --json says about the
// launcher: whether it copied it, and whether it skipped it.
type launcherSaid struct {
	Copied  bool `json:"copied"`
	Skipped bool `json:"skipped"`
}

// assertLauncherDocument fails unless the launcher of the document of phpv
// setup --json says what want says.
func assertLauncherDocument(t *testing.T, stdout string, want launcherSaid) {
	t.Helper()

	var document struct {
		Launcher launcherSaid `json:"launcher"`
	}

	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode the document of phpv setup --json %q: %v", stdout, err)
	}

	if document.Launcher != want {
		t.Errorf("the launcher of phpv setup --json says %+v, want %+v: %s", document.Launcher, want, stdout)
	}
}
