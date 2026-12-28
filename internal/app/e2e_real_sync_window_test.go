//go:build e2e && windows

// The real end-to-end test of the window of phpv sync, which runs it against a
// real PHP and the real Composer, like those of e2e_real_sync_test.go, and runs
// in e2e-real.yml with them.

package app_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// TestRealPHP_SyncWindowLeavesALaravelProjectReady does not call t.Parallel:
// it shares the folder of cached zips with the other real tests, and two of
// them cannot fill or tidy it at once.
func TestRealPHP_SyncWindowLeavesALaravelProjectReady(t *testing.T) {
	root, project := laravelFolders(t)
	url := startZipCache(t)
	phpv := realPHPVIn(t, root, url, project)
	installReal(t, phpv, root, "8.4", true)
	installReal(t, phpv, root, "8.5", false)
	runJSON(t, phpv, "install", "composer")

	ini := filepath.Join(root, "versions", "8.5", "php.ini")

	other, err := os.ReadFile(ini)
	if err != nil {
		t.Fatal(err)
	}

	// The window opens with the extensions of the project marked: ctrl+s
	// saves them, and the hint of that key shows once the lists are read.
	s := openSession(t, realDeps(t, root, url, project, []string{"sync"}))
	s.waitFor("ctrl+s")
	s.press("ctrl+s")
	s.waitFor("Saved in PHP 8.4.")
	// The lists are read again with each PHP after a save, and until then
	// leaving asks. Their keys show once they are read.
	s.waitFor("ctrl+s save  v change PHP")

	if got := s.quit(); got.code != 0 {
		t.Errorf("phpv sync in its window = exit %d, stderr %q, want exit 0", got.code, got.stderr)
	}

	needing := []string{"fileinfo", "mbstring", "openssl"}
	assertListedIn(t, root, "8.4", needing, nil)
	assertListedIn(t, root, "8.5", nil, needing)

	if now, err := os.ReadFile(ini); err != nil || !bytes.Equal(now, other) {
		t.Errorf("the php.ini of 8.5 changed, or cannot be read: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "config", "8.5.toml")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(config/8.5.toml) error = %v, want none written", err)
	}

	// The real Composer, with the PHP of the window, accepts the platform. No
	// official build has redis, which a package of the lock file asks for.
	got := realComposer(root)("install", "--dry-run", "--no-ansi", "--ignore-platform-req=ext-redis", "--working-dir", project)
	if got.code != 0 {
		t.Errorf("composer install --dry-run = exit %d, stdout %q, stderr %q, want exit 0", got.code, got.stdout, got.stderr)
	}

	t.Logf("composer install --dry-run said:\n%s%s", got.stdout, got.stderr)
}
