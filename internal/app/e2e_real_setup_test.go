//go:build e2e && windows

// The real end-to-end tests of phpv setup turn two real PHP builds that phpv
// installed into a PowerShell phpv installation, and migrate it, once with the
// old script in a folder of its own and once with it in the phpv folder. They
// run in e2e-real.yml with the others, and by themselves with:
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

// leftScript is where the PowerShell phpv left its script, and what phpv setup
// must then report of it.
type leftScript struct {
	// ps1 and cmd are the two files of the old script. phpv leaves both where
	// they are.
	ps1, cmd string
	// oldScript is old_script of the document: the folder to delete, or nil
	// when the script lives in the phpv folder and phpv names its files.
	oldScript any
	// oldFiles is old_files of the document: the two files, in the order of
	// the spec, or an empty list when phpv names a folder instead.
	oldFiles []any
	// path is the user PATH that the migration must leave.
	path string
}

// TestRealPHP_SetupMigratesAPowerShellPhpvInstallation does not call
// t.Parallel, and nor does the test below it: they install real PHP builds,
// so they share the folder of cached zips with the other real tests, and two
// of them cannot fill or tidy it at once.
func TestRealPHP_SetupMigratesAPowerShellPhpvInstallation(t *testing.T) {
	migrateRealInstallation(t, leaveScriptBesideThePhpvFolder)
}

func TestRealPHP_SetupMigratesAPowerShellPhpvInstalledInThePhpvFolder(t *testing.T) {
	migrateRealInstallation(t, leaveScriptInThePhpvFolder)
}

// migrateRealInstallation installs two real PHP builds, turns the installation
// into a PowerShell phpv with the old script that place leaves, and checks
// phpv setup.
func migrateRealInstallation(t *testing.T, place func(t *testing.T, root string) leftScript) {
	t.Helper()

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

	old := leavePowerShellPhpv(t, root, versions, place)
	key.Set("Path", strings.Join([]string{`C:\Windows`, filepath.Dir(old.cmd), `%PHPV_HOME%\composer`, `%USERPROFILE%\bin`}, ";"))

	before := readPHPStates(t, root, versions)
	original := readPowerShellIni(t, root, versions)

	document := runJSON(t, phpv, "setup")
	assertRealMigration(t, document, root, old)

	if path, _ := key.Value("Path"); path != old.path {
		t.Errorf("the user PATH after phpv setup = %q, want %q", path, old.path)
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

	assertThere(t, filepath.Join(root, "composer", "composer.phar"), old.ps1, old.cmd, filepath.Join(root, "config", "global.toml"))

	again := runJSON(t, phpv, "setup")
	if again["migration"] != nil || broadcasts.Load() != 1 {
		t.Errorf("a second phpv setup migrated %v with %d broadcasts in all, want null and one broadcast, for the first run", again["migration"], broadcasts.Load())
	}
}

// leavePowerShellPhpv turns the installation of phpv in root into what the
// PowerShell phpv leaves: the php.ini of each of versions written as the
// spec's table says, no config folder, and the launchers of Composer beside
// composer.phar, and the old script where place puts it.
func leavePowerShellPhpv(t *testing.T, root string, versions []string, place func(t *testing.T, root string) leftScript) leftScript {
	t.Helper()

	for _, minor := range versions {
		writePowerShellIni(t, filepath.Join(root, "versions", minor))
	}

	if err := os.RemoveAll(filepath.Join(root, "config")); err != nil {
		t.Fatal(err)
	}

	writeOldLaunchers(t, root)

	return place(t, root)
}

// leaveScriptBesideThePhpvFolder puts the old script in a folder of its own,
// which phpv names for the user to delete, and its command in the bin folder
// of that one. The migration takes that bin folder off the PATH.
func leaveScriptBesideThePhpvFolder(t *testing.T, root string) leftScript {
	t.Helper()

	script, command := writeOldScript(t, root)

	return leftScript{
		ps1:       filepath.Join(script, "phpv.ps1"),
		cmd:       filepath.Join(command, "phpv.cmd"),
		oldScript: script,
		oldFiles:  []any{},
		path:      filepath.Join(root, "bin") + ";" + filepath.Join(root, "current") + ";" + filepath.Join(root, "composer", "vendor", "bin") + `;C:\Windows;%USERPROFILE%\bin`,
	}
}

// leaveScriptInThePhpvFolder puts phpv.ps1 in the phpv folder and phpv.cmd in
// its bin folder, as the PowerShell phpv was installed by default. phpv names
// the two files, not the folder, and keeps bin on the PATH, where it already
// was.
func leaveScriptInThePhpvFolder(t *testing.T, root string) leftScript {
	t.Helper()

	bin := filepath.Join(root, "bin")
	writeOldScriptAt(t, root, bin)

	ps1, cmd := filepath.Join(root, "phpv.ps1"), filepath.Join(bin, "phpv.cmd")

	return leftScript{
		ps1:      ps1,
		cmd:      cmd,
		oldFiles: []any{ps1, cmd},
		path:     `C:\Windows;` + bin + ";" + filepath.Join(root, "current") + ";" + filepath.Join(root, "composer", "vendor", "bin") + `;%USERPROFILE%\bin`,
	}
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
// and the old script named as old says.
func assertRealMigration(t *testing.T, document map[string]any, root string, old leftScript) {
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

	if migration["old_script"] != old.oldScript {
		t.Errorf("phpv setup --json migration.old_script = %v, want %v", migration["old_script"], old.oldScript)
	}

	if diff := cmp.Diff(old.oldFiles, migration["old_files"]); diff != "" {
		t.Errorf("phpv setup --json migration.old_files (-want +got):\n%s", diff)
	}

	global, _ := migration["global"].([]any)
	if len(global) == 0 {
		t.Errorf("phpv setup --json migration.global is empty, want the extensions that the PowerShell phpv turned on")
	}
}
