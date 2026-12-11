//go:build e2e && windows

// The real end-to-end test of phpv setup turns two real PHP builds that phpv
// installed into a PowerShell phpv installation, and migrates it. It runs in
// e2e-real.yml with the others, and by itself with:
//
//	go test -tags e2e -count=1 -run '^TestRealPHP_Setup' ./internal/app
//
// It writes only below a throwaway registry key and never broadcasts.

package app_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/app"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// phpState is what a PHP reports of itself: the modules that php -m lists,
// sorted, and every setting that ini_get_all(null, false) reports.
type phpState struct {
	Modules  []string
	Settings map[string]string
}

// readPHPState starts the php.exe of the version folder dir with its php.ini,
// as it is now, and returns what it reports.
func readPHPState(t *testing.T, dir string) phpState {
	t.Helper()

	php := phpexec.New(filepath.Join(dir, "php.exe"))
	ini := filepath.Join(dir, "php.ini")

	modules, err := php.Modules(t.Context(), ini)
	if err != nil {
		t.Fatalf("php -m in %s: %v", dir, err)
	}

	settings, err := php.Settings(t.Context(), ini)
	if err != nil {
		t.Fatalf("read the settings of PHP in %s: %v", dir, err)
	}

	return phpState{Modules: slices.Sorted(slices.Values(modules)), Settings: settings}
}

// TestRealPHP_SetupMigratesAPowerShellPhpvInstallation does not call
// t.Parallel: it installs two real PHP builds, so it shares the folder of
// cached zips with the other real tests, and two of them cannot fill or
// tidy it at once.
func TestRealPHP_SetupMigratesAPowerShellPhpvInstallation(t *testing.T) {
	// An ASCII folder: PHP reads the absolute extension_dir of the php.ini
	// of the PowerShell phpv through Windows' ANSI functions, so in a folder
	// with letters beyond ASCII it would load no extension, and there would
	// be nothing for the migration to keep.
	root := filepath.Join(t.TempDir(), "phpv")
	versions := []string{"8.4", "8.5"}

	key := platformtest.NewUserEnvKey(t)
	broadcasts := new(atomic.Int32)

	binary := filepath.Join(t.TempDir(), "phpv.exe")
	if err := os.WriteFile(binary, []byte("the phpv binary that runs"), 0o700); err != nil {
		t.Fatal(err)
	}

	phpv := realPHPVIn(t, root, startZipCache(t), t.TempDir(), func(deps *app.Deps) {
		deps.UserEnvKey = key.Subkey
		deps.Executable = binary
		deps.Version = "v0.1.0"
		deps.Broadcast = func() error {
			broadcasts.Add(1)

			return nil
		}
	})

	installReal(t, phpv, root, "8.4", true)
	installReal(t, phpv, root, "8.5", false)

	script, command := leavePowerShellPhpv(t, root, versions)
	key.Set("Path", strings.Join([]string{`C:\Windows`, command, `%PHPV_HOME%\composer`, `%USERPROFILE%\bin`}, ";"))

	before := readPHPStates(t, root, versions)
	original := readPowerShellIni(t, root, versions)

	document := runJSON(t, phpv, "setup")
	assertRealMigration(t, document, root, script)

	if path, _ := key.Value("Path"); path != filepath.Join(root, "bin")+";"+filepath.Join(root, "current")+`;C:\Windows;%USERPROFILE%\bin` {
		t.Errorf("the user PATH after phpv setup = %q, want the old command and the composer folder gone", path)
	}

	for minor, state := range before {
		dir := filepath.Join(root, "versions", minor)

		after := readPHPState(t, dir)

		// phpv sets extension_dir to ext, beside php.exe, and a layer cannot
		// set it: it is the one setting that changes, and PHP finds the same
		// DLLs through it.
		if after.Settings["extension_dir"] != "ext" {
			t.Errorf("PHP %s reads extension_dir as %q after phpv setup, want ext", minor, after.Settings["extension_dir"])
		}

		delete(state.Settings, "extension_dir")
		delete(after.Settings, "extension_dir")

		if diff := cmp.Diff(state, after); diff != "" {
			t.Errorf("php -m and ini_get_all() of PHP %s after phpv setup (-before +after):\n%s", minor, diff)
		}

		if backup, _ := os.ReadFile(filepath.Join(dir, "php.ini.phpv-bak")); string(backup) != original[minor] {
			t.Errorf("php.ini.phpv-bak of PHP %s = %q, want the php.ini of the PowerShell phpv", minor, backup)
		}
	}

	assertThere(t,
		filepath.Join(root, "composer", "composer.phar"), filepath.Join(script, "phpv.ps1"), filepath.Join(command, "phpv.cmd"),
		filepath.Join(root, "config", "global.toml"),
	)

	again := runJSON(t, phpv, "setup")
	if again["migration"] != nil || broadcasts.Load() != 1 {
		t.Errorf("a second phpv setup migrated %v with %d broadcasts in all, want null and one broadcast, for the first run", again["migration"], broadcasts.Load())
	}
}

// leavePowerShellPhpv turns the installation of phpv in root into what the
// PowerShell phpv leaves: the php.ini of each of versions written as the
// spec's table says, no config folder, and the launchers of Composer beside
// composer.phar. It returns the folder of the old script and the one of its
// command.
func leavePowerShellPhpv(t *testing.T, root string, versions []string) (script, command string) {
	t.Helper()

	for _, minor := range versions {
		writePowerShellIni(t, filepath.Join(root, "versions", minor))
	}

	if err := os.RemoveAll(filepath.Join(root, "config")); err != nil {
		t.Fatal(err)
	}

	writeOldLaunchers(t, root)

	return writeOldScript(t, root)
}

// assertThere fails the test for each of paths that does not exist after
// phpv setup.
func assertThere(t *testing.T, paths ...string) {
	t.Helper()

	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s after phpv setup: %v, want it there", path, err)
		}
	}
}

// readPowerShellIni returns the php.ini of each of versions, by version.
func readPowerShellIni(t *testing.T, root string, versions []string) map[string]string {
	t.Helper()

	texts := map[string]string{}

	for _, minor := range versions {
		text, err := os.ReadFile(filepath.Join(root, "versions", minor, "php.ini"))
		if err != nil {
			t.Fatal(err)
		}

		texts[minor] = string(text)
	}

	return texts
}

// readPHPStates returns what the PHP of each of versions reports with its
// php.ini as it is now, by version.
func readPHPStates(t *testing.T, root string, versions []string) map[string]phpState {
	t.Helper()

	states := map[string]phpState{}
	for _, minor := range versions {
		states[minor] = readPHPState(t, filepath.Join(root, "versions", minor))
	}

	return states
}

// assertRealMigration checks the migration of the document that phpv setup
// printed: both versions written with a backup, the old launchers deleted
// and the folder of the old script named.
func assertRealMigration(t *testing.T, document map[string]any, root, script string) {
	t.Helper()

	migration, _ := document["migration"].(map[string]any)
	if migration == nil {
		t.Fatalf("phpv setup --json migration = %v, want the migration of a PowerShell phpv", document["migration"])
	}

	var got []any

	entries, _ := migration["versions"].([]any)
	for _, entry := range entries {
		fields, _ := entry.(map[string]any)
		got = append(got, []any{fields["version"], fields["written"], fields["backup"]})
	}

	want := []any{
		[]any{"8.4", true, filepath.Join(root, "versions", "8.4", "php.ini.phpv-bak")},
		[]any{"8.5", true, filepath.Join(root, "versions", "8.5", "php.ini.phpv-bak")},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("phpv setup --json migration.versions, as version, written and backup (-want +got):\n%s", diff)
	}

	deleted := []any{filepath.Join(root, "composer", "composer.bat"), filepath.Join(root, "composer", "composer")}
	if diff := cmp.Diff(deleted, migration["deleted"]); diff != "" {
		t.Errorf("phpv setup --json migration.deleted (-want +got):\n%s", diff)
	}

	if migration["old_script"] != script {
		t.Errorf("phpv setup --json migration.old_script = %v, want %q", migration["old_script"], script)
	}

	global, _ := migration["global"].([]any)
	if len(global) == 0 {
		t.Errorf("phpv setup --json migration.global is empty, want the extensions that the PowerShell phpv turned on")
	}
}
