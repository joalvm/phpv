package app_test

import (
	"encoding/json"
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
