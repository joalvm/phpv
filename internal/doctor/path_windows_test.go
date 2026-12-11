package doctor

import (
	"crypto/rand"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// pathOf returns a PATH made of dirs, in order.
func pathOf(dirs ...string) string {
	return strings.Join(dirs, ";")
}

func TestPHPInPath_IsOkWhenThePHPOfPhpvRunsFirst(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.activate(t, "8.5", "php.exe")
	other := writeFiles(t, filepath.Join(filepath.Dir(f.home.Root()), "xampp", "php"), "php.exe")
	current := filepath.Join(f.home.CurrentPath(), "php.exe")

	tests := []struct {
		name string
		path string
	}{
		{name: "phpv_first", path: pathOf(f.home.CurrentPath(), filepath.Dir(other[0]))},
		{name: "other_case_and_trailing_backslash", path: pathOf(strings.ToUpper(f.home.CurrentPath())+`\`, filepath.Dir(other[0]))},
		{name: "between_double_quotes", path: pathOf(`"`+f.home.CurrentPath()+`"`, filepath.Dir(other[0]))},
		{name: "empty_entries_and_missing_folders_before", path: pathOf("", filepath.Join(f.home.Root(), "missing"), f.home.CurrentPath())},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			g := f.withPath(tc.path)

			want := Result{ID: "php_in_path", Status: StatusOK, Message: Text{Key: "doctor.php_in_path_ok", Args: []any{current}}}
			if diff := cmp.Diff(want, result(t, g.service().Run(t.Context()), "php_in_path")); diff != "" {
				t.Errorf("php_in_path over PATH %q (-want +got):\n%s", tc.path, diff)
			}
		})
	}
}

func TestPHPInPath_FindsThePHPOfPhpvThroughAVariableThatTheShellExpands(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	// The PATH of a terminal can hold %LOCALAPPDATA%\phpv\current as the user
	// wrote it, which a shell expands when it looks for a program.
	local := t.TempDir()
	f.home = home.New(filepath.Join(local, "phpv"), home.Options{})
	f.activate(t, "8.5", "php.exe")
	f.env["LOCALAPPDATA"] = local
	f.env["PATH"] = `%LOCALAPPDATA%\phpv\current`

	got := result(t, f.service().Run(t.Context()), "php_in_path")
	if got.Status != StatusOK {
		t.Errorf("php_in_path over an unexpanded %%LOCALAPPDATA%%\\phpv\\current = %+v, want ok", got)
	}
}

func TestPHPInPath_NamesTheProgramsThatRunBeforeThePHPOfPhpv(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.activate(t, "8.5", "php.exe")
	dir := filepath.Dir(f.home.Root())
	xampp := writeFiles(t, filepath.Join(dir, "xampp", "php"), "php.exe")
	laragon := writeFiles(t, filepath.Join(dir, "laragon ñandú"), "php.bat")

	tests := []struct {
		name  string
		path  string
		items []string
	}{
		{name: "another_php_exe", path: pathOf(filepath.Dir(xampp[0]), f.home.CurrentPath()), items: xampp},
		{name: "a_php_bat", path: pathOf(filepath.Dir(laragon[0]), f.home.CurrentPath()), items: laragon},
		{
			name:  "two_in_the_order_of_the_path",
			path:  pathOf(filepath.Dir(laragon[0]), filepath.Dir(xampp[0]), f.home.CurrentPath()),
			items: []string{laragon[0], xampp[0]},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			g := f.withPath(tc.path)

			want := Result{
				ID: "php_in_path", Status: StatusProblem, Items: tc.items,
				Message: Text{Key: "doctor.php_in_path_other", Args: []any{strings.Join(tc.items, ", ")}},
				Hint:    Text{Key: "doctor.php_in_path_other_hint"},
			}
			if diff := cmp.Diff(want, result(t, g.service().Run(t.Context()), "php_in_path")); diff != "" {
				t.Errorf("php_in_path over PATH %q (-want +got):\n%s", tc.path, diff)
			}
		})
	}
}

func TestPHPInPath_NamesThatThePHPOfPhpvIsNotInThePath(t *testing.T) {
	t.Parallel()

	current := func(f fixture) string { return filepath.Join(f.home.CurrentPath(), "php.exe") }

	tests := []struct {
		name     string
		userPath func(f fixture) (set bool, path string)
		wantHint string
	}{
		{
			name:     "current_in_the_user_path",
			userPath: func(f fixture) (bool, string) { return true, `C:\Windows;` + f.home.CurrentPath() },
			wantHint: "doctor.php_in_path_none_new_terminal",
		},
		{
			name:     "current_in_the_user_path_between_double_quotes",
			userPath: func(f fixture) (bool, string) { return true, `C:\Windows;"` + f.home.CurrentPath() + `"` },
			wantHint: "doctor.php_in_path_none_new_terminal",
		},
		{
			name: "current_in_the_user_path_in_other_case_with_a_trailing_backslash",
			userPath: func(f fixture) (bool, string) {
				return true, `C:\Windows;` + strings.ToUpper(f.home.CurrentPath()) + `\`
			},
			wantHint: "doctor.php_in_path_none_new_terminal",
		},
		{
			name:     "current_missing_in_the_user_path",
			userPath: func(f fixture) (bool, string) { return true, `C:\Windows;` + f.home.BinDir() },
			wantHint: "doctor.php_in_path_none_setup",
		},
		{
			name:     "the_user_path_has_no_value",
			userPath: func(fixture) (bool, string) { return false, "" },
			wantHint: "doctor.php_in_path_none_setup",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			f.activate(t, "8.5", "php.exe")
			f.env["PATH"] = `C:\nowhere`

			key := platformtest.NewUserEnvKey(t)
			if set, path := tc.userPath(f); set {
				key.Set("Path", path)
			}

			f.options.UserEnvKey = key.Subkey
			before := key.Snapshot()

			want := Result{
				ID: "php_in_path", Status: StatusProblem, Items: []string{current(f)},
				Message: Text{Key: "doctor.php_in_path_none", Args: []any{current(f)}},
				Hint:    Text{Key: tc.wantHint},
			}
			if diff := cmp.Diff(want, result(t, f.service().Run(t.Context()), "php_in_path")); diff != "" {
				t.Errorf("php_in_path (-want +got):\n%s", diff)
			}

			if diff := cmp.Diff(before, key.Snapshot()); diff != "" {
				t.Errorf("the user environment after the check (-before +after):\n%s", diff)
			}
		})
	}
}

func TestPHPInPath_AsksSetupWhenTheUserPathCannotBeRead(t *testing.T) {
	t.Parallel()

	missing := newFixture(t)
	missing.activate(t, "8.5", "php.exe")
	// No such key below HKEY_CURRENT_USER can be opened.
	missing.options.UserEnvKey = `Software\phpv-test-` + rand.Text()

	noKey := newFixture(t)
	noKey.activate(t, "8.5", "php.exe")

	for name, f := range map[string]fixture{"key_that_does_not_exist": missing, "no_key": noKey} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := result(t, f.service().Run(t.Context()), "php_in_path")
			if got.Status != StatusProblem || got.Hint.Key != "doctor.php_in_path_none_setup" || got.Err != nil {
				t.Errorf("php_in_path with an unreadable user PATH = %+v, want the problem with the hint to run phpv setup", got)
			}
		})
	}
}

func TestComposerInPath_ComparesTheLauncherOfPhpvWithTheFirstComposer(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.activate(t, "8.5", "php.exe")

	launcher := writeFiles(t, f.home.BinDir(), "composer.exe")[0]
	dir := filepath.Dir(f.home.Root())
	setup := writeFiles(t, filepath.Join(dir, "ComposerSetup", "bin"), "composer.bat")
	scoop := writeFiles(t, filepath.Join(dir, "scoop", "shims"), "composer.exe")

	tests := []struct {
		name string
		path string
		want Result
	}{
		{
			name: "launcher_first",
			path: pathOf(f.home.BinDir(), filepath.Dir(setup[0])),
			want: Result{ID: "composer_in_path", Status: StatusOK, Message: Text{Key: "doctor.composer_in_path_ok", Args: []any{launcher}}},
		},
		{
			name: "composer_setup_first",
			path: pathOf(filepath.Dir(setup[0]), f.home.BinDir()),
			want: Result{
				ID: "composer_in_path", Status: StatusProblem, Items: setup,
				Message: Text{Key: "doctor.composer_in_path_other", Args: []any{setup[0]}},
				Hint:    Text{Key: "doctor.composer_in_path_other_hint"},
			},
		},
		{
			name: "two_before_the_launcher",
			path: pathOf(filepath.Dir(setup[0]), filepath.Dir(scoop[0]), f.home.BinDir()),
			want: Result{
				ID: "composer_in_path", Status: StatusProblem, Items: []string{setup[0], scoop[0]},
				Message: Text{Key: "doctor.composer_in_path_other", Args: []any{setup[0] + ", " + scoop[0]}},
				Hint:    Text{Key: "doctor.composer_in_path_other_hint"},
			},
		},
		{
			name: "launcher_not_in_the_path",
			path: pathOf(filepath.Dir(setup[0])),
			want: Result{
				ID: "composer_in_path", Status: StatusProblem, Items: []string{launcher},
				Message: Text{Key: "doctor.composer_in_path_none", Args: []any{launcher}},
				Hint:    Text{Key: "doctor.composer_in_path_none_setup"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			g := f.withPath(tc.path)

			if diff := cmp.Diff(tc.want, result(t, g.service().Run(t.Context()), "composer_in_path")); diff != "" {
				t.Errorf("composer_in_path over PATH %q (-want +got):\n%s", tc.path, diff)
			}
		})
	}
}

func TestComposerInPath_AsksForANewTerminalWhenTheUserPathHoldsTheBinFolder(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.activate(t, "8.5", "php.exe")
	launcher := writeFiles(t, f.home.BinDir(), "composer.exe")[0]

	key := platformtest.NewUserEnvKey(t)
	key.Set("Path", `"`+f.home.BinDir()+`";`+f.home.CurrentPath())
	f.options.UserEnvKey = key.Subkey

	want := Result{
		ID: "composer_in_path", Status: StatusProblem, Items: []string{launcher},
		Message: Text{Key: "doctor.composer_in_path_none", Args: []any{launcher}},
		Hint:    Text{Key: "doctor.composer_in_path_none_new_terminal"},
	}
	if diff := cmp.Diff(want, result(t, f.service().Run(t.Context()), "composer_in_path")); diff != "" {
		t.Errorf("composer_in_path with the bin folder in the user PATH (-want +got):\n%s", diff)
	}
}

func TestComposerInPath_IsSkippedWithoutTheLauncher(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.activate(t, "8.5", "php.exe")
	// A composer that another program put in the PATH is not a reason to
	// compare it with a launcher that does not exist.
	setup := writeFiles(t, filepath.Join(filepath.Dir(f.home.Root()), "ComposerSetup", "bin"), "composer.bat")
	f.env["PATH"] = filepath.Dir(setup[0])

	want := Result{ID: "composer_in_path", Status: StatusSkipped, Message: Text{Key: "doctor.no_launcher"}}
	if diff := cmp.Diff(want, result(t, f.service().Run(t.Context()), "composer_in_path")); diff != "" {
		t.Errorf("composer_in_path without bin\\composer.exe (-want +got):\n%s", diff)
	}
}

func TestPHPInPath_IsSkippedWithoutAnActiveVersion(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	// The PATH holds a php of another folder: with no version active, there is
	// no PHP of phpv to compare it with.
	other := writeFiles(t, filepath.Join(filepath.Dir(f.home.Root()), "xampp", "php"), "php.exe")
	f.env["PATH"] = filepath.Dir(other[0])

	want := Result{ID: "php_in_path", Status: StatusSkipped, Message: Text{Key: "doctor.no_active_version"}}
	if diff := cmp.Diff(want, result(t, f.service().Run(t.Context()), "php_in_path")); diff != "" {
		t.Errorf("php_in_path without an active version (-want +got):\n%s", diff)
	}
}
