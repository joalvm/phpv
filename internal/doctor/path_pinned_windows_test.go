package doctor

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// pinnedFixture returns a fixture with the versions 8.5, the active one, and
// 8.4, each with a php.exe, and the folder of each version.
func pinnedFixture(t *testing.T) (f fixture, active, other string) {
	t.Helper()

	f = newFixture(t)
	f.activate(t, "8.5", "php.exe")

	active, err := f.home.VersionPath("8.5")
	if err != nil {
		t.Fatal(err)
	}

	other, err = f.home.VersionPath("8.4")
	if err != nil {
		t.Fatal(err)
	}

	writeFiles(t, other, "php.exe")

	return f, active, other
}

// pinned returns the result of php_in_path for a first php found at path.
func pinned(path string) Result {
	return Result{
		ID: "php_in_path", Status: StatusProblem, Items: []string{path},
		Message: Text{Key: "doctor.php_in_path_pinned", Args: []any{path}},
		Hint:    Text{Key: "doctor.php_in_path_pinned_hint"},
	}
}

func TestPHPInPath_ReportsTheFolderOfAVersionThatPinsIt(t *testing.T) {
	t.Parallel()

	f, active, other := pinnedFixture(t)
	foreign := writeFiles(t, filepath.Join(filepath.Dir(f.home.Root()), "xampp", "php"), "php.exe")

	tests := []struct {
		name string
		path string
		want Result
	}{
		{
			name: "the_active_version",
			path: pathOf(active, f.home.CurrentPath()),
			want: pinned(filepath.Join(active, "php.exe")),
		},
		{
			name: "another_installed_version",
			path: pathOf(other, f.home.CurrentPath()),
			want: pinned(filepath.Join(other, "php.exe")),
		},
		{
			name: "a_version_with_current_not_in_the_path",
			path: pathOf(other),
			want: pinned(filepath.Join(other, "php.exe")),
		},
		{
			name: "a_version_in_other_case_with_a_trailing_backslash",
			path: pathOf(strings.ToUpper(other) + `\`),
			want: pinned(filepath.Join(strings.ToUpper(other), "php.exe")),
		},
		{
			name: "a_version_between_double_quotes",
			path: pathOf(`"` + other + `"`),
			want: pinned(filepath.Join(other, "php.exe")),
		},
		{
			name: "a_version_by_a_short_name",
			path: pathOf(platformtest.ShortPath(t, other), f.home.CurrentPath()),
			want: pinned(filepath.Join(platformtest.ShortPath(t, other), "php.exe")),
		},
		{
			name: "a_foreign_php_first_keeps_its_own_problem",
			path: pathOf(filepath.Dir(foreign[0]), active),
			want: Result{
				ID: "php_in_path", Status: StatusProblem, Items: foreign,
				Message: Text{Key: "doctor.php_in_path_other", Args: []any{foreign[0]}},
				Hint:    Text{Key: "doctor.php_in_path_other_hint"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tc.want, pathCheck(t, f.withPath(tc.path).service(), "php_in_path"), ignoringTheScreen()); diff != "" {
				t.Errorf("php_in_path over PATH %q (-want +got):\n%s", tc.path, diff)
			}
		})
	}
}

func TestPHPInPath_NamesTheFileThatTheTerminalRunsWhenCurrentIsFirst(t *testing.T) {
	t.Parallel()

	f, _, other := pinnedFixture(t)
	current := f.home.CurrentPath()

	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "current", path: pathOf(current, other), want: filepath.Join(current, "php.exe")},
		{name: "current_by_a_short_name_of_its_parent", path: pathOf(platformtest.ShortPath(t, current), other), want: filepath.Join(platformtest.ShortPath(t, current), "php.exe")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			want := Result{ID: "php_in_path", Status: StatusOK, Message: Text{Key: "doctor.php_in_path_ok", Args: []any{tc.want}}}
			if diff := cmp.Diff(want, pathCheck(t, f.withPath(tc.path).service(), "php_in_path"), ignoringTheScreen()); diff != "" {
				t.Errorf("php_in_path over PATH %q (-want +got):\n%s", tc.path, diff)
			}
		})
	}
}

func TestPHPInPath_DoesNotPinAFileThatIsNotThePHPOfAVersion(t *testing.T) {
	t.Parallel()

	f, _, _ := pinnedFixture(t)
	root := filepath.Dir(f.home.Root())
	outside := writeFiles(t, filepath.Join(root, "xampp", "8.5"), "php.exe")
	batch, err := f.home.VersionPath("8.3")
	if err != nil {
		t.Fatal(err)
	}

	writeFiles(t, batch, "php.bat")
	aside := writeFiles(t, filepath.Join(f.home.VersionsDir(), ".prev-8.4-1"), "php.exe")

	tests := []struct {
		name    string
		path    string
		wantKey string
	}{
		{
			name:    "a_php_exe_in_a_folder_named_like_a_version_outside_versions",
			path:    pathOf(filepath.Dir(outside[0]), f.home.CurrentPath()),
			wantKey: "doctor.php_in_path_other",
		},
		{
			name:    "a_php_bat_in_the_folder_of_a_version",
			path:    pathOf(batch),
			wantKey: "doctor.php_in_path_none",
		},
		{
			name:    "a_php_exe_in_a_folder_of_versions_that_is_no_version",
			path:    pathOf(filepath.Dir(aside[0]), f.home.CurrentPath()),
			wantKey: "doctor.php_in_path_other",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := pathCheck(t, f.withPath(tc.path).service(), "php_in_path")
			if got.Status != StatusProblem || got.Message.Key != tc.wantKey {
				t.Errorf("php_in_path over PATH %q = %+v, want the problem %s", tc.path, got, tc.wantKey)
			}
		})
	}
}
