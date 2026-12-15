package doctor

import (
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/sys/windows"

	"github.com/joalvm/phpv/internal/home"
)

// variableFixture returns a fixture whose phpv folder is the phpv folder of
// a LOCALAPPDATA that its environment defines, with the active version 8.5
// and the launcher of Composer.
func variableFixture(t *testing.T) fixture {
	t.Helper()

	local := t.TempDir()
	f := newFixture(t)
	f.home = home.New(filepath.Join(local, "phpv"), home.Options{})
	f.activate(t, "8.5", "php.exe")
	writeFiles(t, f.home.BinDir(), "composer.exe")
	f.env["LOCALAPPDATA"] = local

	return f
}

func TestInPath_NamesTheEntryThatWindowsDidNotExpand(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		id   string
		path string
		// folder is the folder of phpv that the entry names, and entry the
		// entry as the terminal holds it.
		folder func(home.Home) string
		entry  string
	}{
		{
			name: "php", id: "php_in_path", path: `C:\nowhere;%LOCALAPPDATA%\phpv\current`,
			folder: home.Home.CurrentPath, entry: `%LOCALAPPDATA%\phpv\current`,
		},
		{
			name: "php_with_a_trailing_backslash_and_double_quotes", id: "php_in_path", path: `"%LOCALAPPDATA%\phpv\current\"`,
			folder: home.Home.CurrentPath, entry: `%LOCALAPPDATA%\phpv\current\`,
		},
		{
			name: "composer", id: "composer_in_path", path: `%LOCALAPPDATA%\phpv\bin;C:\nowhere`,
			folder: home.Home.BinDir, entry: `%LOCALAPPDATA%\phpv\bin`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := variableFixture(t)
			f.env["PATH"] = tc.path

			want := Result{
				ID: tc.id, Status: StatusProblem, Items: []string{tc.entry},
				Message: Text{Key: "doctor." + tc.id + "_unexpanded", Args: []any{tc.entry}},
				Hint:    Text{Key: "doctor." + tc.id + "_unexpanded_hint", Args: []any{tc.folder(f.home)}},
			}
			if diff := cmp.Diff(want, pathCheck(t, f.service(), tc.id)); diff != "" {
				t.Errorf("%s over PATH %q, where no shell expands the variable (-want +got):\n%s", tc.id, tc.path, diff)
			}
		})
	}
}

func TestInPath_KeepsTheOrdinaryProblemWhenNoUnexpandedEntryNamesPhpv(t *testing.T) {
	t.Parallel()

	for name, path := range map[string]string{
		"variable_names_another_folder": `%LOCALAPPDATA%\xampp\php`,
		"variable_that_is_not_defined":  `%NOT_DEFINED%\phpv\current`,
		"no_variable_at_all":            `C:\nowhere`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := variableFixture(t)
			f.env["PATH"] = path

			got := pathCheck(t, f.service(), "php_in_path")
			if got.Message.Key != "doctor.php_in_path_none" || got.Hint.Key != "doctor.php_in_path_none_setup" {
				t.Errorf("php_in_path over PATH %q = %+v, want the problem that says PHP is not in the PATH", path, got)
			}
		})
	}
}

func TestInPath_IsOkWhenTheEntryInFullComesBesideTheUnexpandedOne(t *testing.T) {
	t.Parallel()

	f := variableFixture(t)
	f.env["PATH"] = pathOf(`%LOCALAPPDATA%\phpv\current`, f.home.CurrentPath())

	got := pathCheck(t, f.service(), "php_in_path")
	if got.Status != StatusOK {
		t.Errorf("php_in_path over an unexpanded entry and the entry in full = %+v, want ok", got)
	}
}

// shortPath returns the 8.3 spelling of path, or skips the test when the
// volume gives its folders no short names.
func shortPath(t *testing.T, path string) string {
	t.Helper()

	long, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}

	size, err := windows.GetShortPathName(long, nil, 0)
	if err != nil {
		t.Fatalf("GetShortPathName of %s: %v", path, err)
	}

	buffer := make([]uint16, size)
	if _, err := windows.GetShortPathName(long, &buffer[0], size); err != nil {
		t.Fatalf("GetShortPathName of %s: %v", path, err)
	}

	short := windows.UTF16ToString(buffer)
	if short == path {
		t.Skipf("the volume of %s gives no short name to its folders", path)
	}

	return short
}

func TestComposerInPath_CountsAShortNameOfTheBinFolderAsPhpvs(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.activate(t, "8.5", "php.exe")
	writeFiles(t, f.home.BinDir(), "composer.exe")

	bin := shortPath(t, f.home.BinDir())
	want := Result{
		ID: "composer_in_path", Status: StatusOK,
		Message: Text{Key: "doctor.composer_in_path_ok", Args: []any{filepath.Join(bin, "composer.exe")}},
	}

	if diff := cmp.Diff(want, pathCheck(t, f.withPath(bin).service(), "composer_in_path")); diff != "" {
		t.Errorf("composer_in_path over PATH %q, a short name of the bin folder of phpv (-want +got):\n%s", bin, diff)
	}
}
