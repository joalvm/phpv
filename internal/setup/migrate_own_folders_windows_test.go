package setup

import (
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// assertOldFiles fails the test unless the migration of got names no folder
// to delete and the two files of want.
func assertOldFiles(t *testing.T, got Result, want []string) {
	t.Helper()

	if got.Migration == nil || got.Migration.OldScript != nil || cmp.Diff(want, got.Migration.OldFiles) != "" {
		t.Errorf("Run() migration = %+v, want no folder to delete and the files %q", got.Migration, want)
	}
}

// assertPathIs fails the test unless the user PATH of key is want.
func assertPathIs(t *testing.T, key *platformtest.UserEnvKey, want, when string) {
	t.Helper()

	if path, _ := key.Value("Path"); path != want {
		t.Errorf("user PATH %s = %q, want %q", when, path, want)
	}
}

func TestRun_AnOldCommandInTheFoldersOfPhpvStaysOnThePathAndItsFilesAreNamed(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	f := newFixture(t, key.Subkey)

	// The PowerShell phpv lived in the phpv folder: phpv.ps1 in it, and
	// phpv.cmd in bin, which phpv puts on the PATH.
	script, command := f.home.Root(), f.home.BinDir()
	writeText(t, filepath.Join(script, "phpv.ps1"), "# the old script\n")
	writeText(t, filepath.Join(command, "phpv.cmd"), "@echo off\n")
	writeText(t, filepath.Join(f.home.ComposerDir(), "composer.bat"), "@echo off\n")
	f.powerShellVersion(t, "8.4", "")

	original := f.home.BinDir() + ";" + f.home.CurrentPath() + `;C:\Windows`
	key.Set("Path", original)

	first, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("first Run() error = %v", err)
	}

	files := []string{filepath.Join(script, "phpv.ps1"), filepath.Join(command, "phpv.cmd")}
	assertOldFiles(t, first, files)
	assertPathIs(t, key, original, "after the first Run()")

	if len(first.Path.Added) != 0 || len(first.Path.Removed) != 0 {
		t.Errorf("first Run() added %q and removed %q, want phpv to leave its own folders where they are", first.Path.Added, first.Path.Removed)
	}

	for _, path := range files {
		if !exists(path) {
			t.Errorf("%s is gone after the first Run(), want the old files untouched", path)
		}
	}

	second, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("second Run() error = %v", err)
	}

	if second.Migration != nil || len(second.Path.Added) != 0 || len(second.Path.Removed) != 0 {
		t.Errorf("second Run() = migration %+v, added %q, removed %q, want it to recognize nothing and change nothing", second.Migration, second.Path.Added, second.Path.Removed)
	}

	assertPathIs(t, key, original, "after the second Run(), where bin stays first,")
}

func TestRun_AnOldScriptThatHoldsThePhpvFolderLeavesThePathAndIsNeverNamedAsDeletable(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	script, command := oldScript(t)

	// The phpv folder sits inside the folder of the old script.
	f := newFixtureAt(t, filepath.Join(script, "data", "phpv"), key.Subkey)
	f.powerShellVersion(t, "8.4", "")

	key.Set("Path", command+`;C:\Windows`)

	got, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	assertOldFiles(t, got, []string{filepath.Join(script, "phpv.ps1"), filepath.Join(command, "phpv.cmd")})

	if want := []string{command}; cmp.Diff(want, got.Path.Removed) != "" {
		t.Errorf("Run() removed %q from the PATH, want the folder of the old command, %q", got.Path.Removed, want)
	}
}
