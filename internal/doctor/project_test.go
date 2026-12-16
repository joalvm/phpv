package doctor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// projectCheck runs the doctor over f and returns the result of
// project_extensions.
func projectCheck(t *testing.T, f fixture) Result {
	t.Helper()

	return result(t, f.service().Run(t.Context()), "project_extensions")
}

// writeProject writes text as the file name of the project of f.
func writeProject(t *testing.T, f fixture, name, text string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(f.project, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestProjectExtensions_IsSkippedWhenTheFolderIsNoProject(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.activate(t, "8.5")

	// A folder with files that are neither of the two that name extensions.
	writeProject(t, f, "composer.phar", "not a manifest")

	want := Result{ID: "project_extensions", Status: StatusSkipped, Message: Text{Key: "doctor.no_project"}}
	if diff := cmp.Diff(want, projectCheck(t, f), ignoringTheScreen()); diff != "" {
		t.Errorf("project_extensions in a folder with neither composer.json nor composer.lock (-want +got):\n%s", diff)
	}
}

func TestProjectExtensions_IsSkippedWithNoActiveVersion(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeProject(t, f, "composer.json", `{"require": {"ext-redis": "*"}}`)

	want := Result{ID: "project_extensions", Status: StatusSkipped, Message: Text{Key: "doctor.no_active_version"}}
	if diff := cmp.Diff(want, projectCheck(t, f), ignoringTheScreen()); diff != "" {
		t.Errorf("project_extensions of a project with no active version (-want +got):\n%s", diff)
	}
}

func TestProjectExtensions_FailsWhenAProjectFileCannotBeRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		write func(t *testing.T, f fixture)
	}{
		{name: "invalid_composer_json", write: func(t *testing.T, f fixture) {
			t.Helper()
			writeProject(t, f, "composer.json", `{"require": `)
		}},
		{name: "invalid_composer_lock", write: func(t *testing.T, f fixture) {
			t.Helper()
			writeProject(t, f, "composer.lock", "nothing")
		}},
		{name: "composer_json_that_is_a_folder", write: func(t *testing.T, f fixture) {
			t.Helper()

			if err := os.Mkdir(filepath.Join(f.project, "composer.json"), 0o750); err != nil {
				t.Fatal(err)
			}
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			f.activate(t, "8.5")
			tc.write(t, f)

			// Even with no PHP to run: the project is read first.
			got := projectCheck(t, f)
			if got.Err == nil || got.Status != StatusProblem || got.Message.Key != "" {
				t.Errorf("project_extensions with %s = %+v, want a problem with the error that stopped it", tc.name, got)
			}
		})
	}
}

func TestProjectExtensions_FailsWhenTheWorkingFolderIsUnknown(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.options.Getwd = func() (string, error) { return "", os.ErrPermission }

	if got := projectCheck(t, f); got.Err == nil || got.Status != StatusProblem {
		t.Errorf("project_extensions with no working folder = %+v, want a problem with the error that stopped it", got)
	}
}
