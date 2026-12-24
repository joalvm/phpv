package doctor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform"
)

// damage gives f the folder of each minor version of minors with no php.exe.
func (f fixture) damage(t *testing.T, minors ...string) {
	t.Helper()

	for _, minor := range minors {
		if err := os.MkdirAll(filepath.Join(f.home.VersionsDir(), minor), 0o750); err != nil {
			t.Fatal(err)
		}
	}
}

func TestVersions_CountsTheCompleteOnes(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeFiles(t, filepath.Join(f.home.VersionsDir(), "8.4"), "php.exe")
	writeFiles(t, filepath.Join(f.home.VersionsDir(), "8.5"), "php.exe")

	got := f.service().versionFolders()

	want := Result{ID: "versions", Status: StatusOK, Message: Text{Key: "doctor.versions_ok"}}
	if diff := cmp.Diff(want, got, ignoringTheScreen()); diff != "" {
		t.Errorf("versionFolders() (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(counted("versions_ok_count", 2, 2), got.Datum); diff != "" {
		t.Errorf("the datum of versionFolders() (-want +got):\n%s", diff)
	}
}

func TestVersions_NamesEveryDamagedOneWithTheCommandThatRepairsIt(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeFiles(t, filepath.Join(f.home.VersionsDir(), "8.5"), "php.exe")
	f.damage(t, "8.4", "8.3")

	got := f.service().versionFolders()

	want := Result{
		ID: "versions", Status: StatusProblem,
		Message: Text{Key: "doctor.versions_damaged", Args: []any{"8.3, 8.4"}},
		Hint:    Text{Key: "doctor.versions_damaged_hint"},
		Items:   []string{"8.3", "8.4"},
	}
	if diff := cmp.Diff(want, got, ignoringTheScreen()); diff != "" {
		t.Errorf("versionFolders() (-want +got):\n%s", diff)
	}

	steps := []Text{say("versions_damaged_fix", "8.3", "8.3"), say("versions_damaged_fix", "8.4", "8.4")}
	if diff := cmp.Diff(steps, got.Steps); diff != "" {
		t.Errorf("the steps of versionFolders() (-want +got):\n%s", diff)
	}
}

func TestRun_ReportsADamagedActiveVersionAndExpectsEveryError(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.damage(t, "8.4")

	if err := platform.SetJunction(f.home.CurrentPath(), filepath.Join(f.home.VersionsDir(), "8.4")); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(f.project, "composer.json"), []byte(`{"require": {"ext-gd": "*"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	report := f.service().Run(t.Context())

	want := Result{
		ID: "php_ini_read", Status: StatusProblem,
		Message: Text{Key: "doctor.php_ini_read_damaged", Args: []any{"8.4"}},
		Hint:    Text{Key: "doctor.php_ini_read_damaged_hint", Args: []any{"8.4"}},
		Items:   []string{"8.4"},
	}
	read := result(t, report, "php_ini_read")
	if diff := cmp.Diff(want, read, ignoringTheScreen()); diff != "" {
		t.Errorf("php_ini_read (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]Text{say("versions_damaged_fix", "8.4", "8.4")}, read.Steps); diff != "" {
		t.Errorf("the steps of php_ini_read (-want +got):\n%s", diff)
	}

	project := result(t, report, "project_extensions")
	if project.Status != StatusSkipped || project.Message.Key != "doctor.active_damaged" {
		t.Errorf("project_extensions = %q %q, want it skipped for the damaged version", project.Status, project.Message.Key)
	}

	for _, check := range report.Checks {
		if check.Err != nil {
			t.Errorf("%s stopped on %v, want no error", check.ID, check.Err)
		}
	}
}
