package setup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpini"
)

func TestDeleteLaunchers_ListsTheOnesItDeletedAndSkipsOneThatIsGone(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	bat, bare, gone := filepath.Join(dir, "composer.bat"), filepath.Join(dir, "composer"), filepath.Join(dir, "gone")
	writeText(t, bat, "@echo off\n")
	writeText(t, bare, "#!/bin/sh\n")

	migration := &Migration{Deleted: []string{}}

	if err := deleteLaunchers([]string{bat, gone, bare}, migration); err != nil {
		t.Fatalf("deleteLaunchers() error = %v", err)
	}

	if diff := cmp.Diff([]string{bat, bare}, migration.Deleted); diff != "" {
		t.Errorf("deleteLaunchers() listed (-want +got):\n%s", diff)
	}

	for _, path := range []string{bat, bare} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("stat of %s after deleteLaunchers() = %v, want it gone", path, err)
		}
	}
}

func TestDeleteLaunchers_StopsAtALauncherThatCannotBeDeletedAndKeepsWhatItDeleted(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	bat, bare := filepath.Join(dir, "composer.bat"), filepath.Join(dir, "composer")
	writeText(t, bat, "@echo off\n")

	// A folder with a file inside, in the place of the second launcher: no
	// system deletes it as a file.
	writeText(t, filepath.Join(bare, "inside"), "")

	migration := &Migration{Deleted: []string{}}

	if err := deleteLaunchers([]string{bat, bare}, migration); err == nil {
		t.Fatalf("deleteLaunchers() with a folder as a launcher error = nil, want the error of the delete")
	}

	if diff := cmp.Diff([]string{bat}, migration.Deleted); diff != "" {
		t.Errorf("deleteLaunchers() listed (-want +got):\n%s", diff)
	}
}

func TestMigration_PrintsEachListAsAnArrayAndAMissingScriptAsNull(t *testing.T) {
	t.Parallel()

	got, err := json.Marshal(Migration{Versions: []phpini.ImportedVersion{}, Global: []phpini.ChangedName{}, Deleted: []string{}, OldFiles: []string{}})
	if err != nil {
		t.Fatal(err)
	}

	if want := `{"versions":[],"global":[],"deleted":[],"old_script":null,"old_files":[]}`; string(got) != want {
		t.Errorf("json of a migration with nothing in it = %s, want %s", got, want)
	}
}

func TestMigration_PrintsTheTwoOldFilesBesideANullScriptWhenTheOldScriptSharesTheFolderOfPhpv(t *testing.T) {
	t.Parallel()

	files := []string{`C:\phpv\phpv.ps1`, `C:\phpv\bin\phpv.cmd`}

	got, err := json.Marshal(Migration{
		Versions: []phpini.ImportedVersion{}, Global: []phpini.ChangedName{}, Deleted: []string{}, OldFiles: files,
	})
	if err != nil {
		t.Fatal(err)
	}

	want := `{"versions":[],"global":[],"deleted":[],"old_script":null,"old_files":["C:\\phpv\\phpv.ps1","C:\\phpv\\bin\\phpv.cmd"]}`
	if string(got) != want {
		t.Errorf("json of a migration whose old script shares the phpv folder = %s, want %s", got, want)
	}
}
