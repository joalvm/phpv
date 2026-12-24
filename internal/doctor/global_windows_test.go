package doctor

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// globalMachine is a machine whose PHP and Composer launcher are those of
// phpv, with another PHP beside them and the global commands of names.
func globalMachine(t *testing.T, names ...string) (f fixture, otherPHP string) {
	t.Helper()

	f = newFixture(t)
	f.activate(t, "8.5", "php.exe")
	writeFiles(t, f.home.BinDir(), "composer.exe")
	otherPHP = writeFiles(t, filepath.Join(filepath.Dir(f.home.Root()), "xampp", "php"), "php.exe")[0]

	if names != nil {
		writeFiles(t, f.home.ComposerBinDir(), names...)
	}

	return f, otherPHP
}

func TestPHPInPath_SaysThatTheOtherPHPRunsTheGlobalCommands(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files []string
		want  string
	}{
		{name: "no_folder"},
		{name: "empty_folder", files: []string{}},
		{name: "one", files: []string{"laravel.bat"}, want: "laravel"},
		{name: "three", files: []string{"pint.bat", "laravel.bat", "Envoy.bat"}, want: "Envoy"},
		{name: "no_bat", files: []string{"laravel"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f, other := globalMachine(t, tc.files...)
			path := pathOf(filepath.Dir(other), f.home.CurrentPath())

			message := say("php_in_path_other", other)
			if tc.want != "" {
				message = say("sentences", message, say("php_in_path_other_global", tc.want))
			}

			got := pathCheck(t, f.withPath(path).service(), "php_in_path")
			if diff := cmp.Diff(message, got.Message, ignoringTheScreen()); diff != "" {
				t.Errorf("php_in_path message with global commands %q (-want +got):\n%s", tc.files, diff)
			}
		})
	}
}

func TestPHPInPath_APinnedVersionSaysNothingOfTheGlobalCommands(t *testing.T) {
	t.Parallel()

	f, _ := globalMachine(t, "laravel.bat")
	pinned := filepath.Join(f.home.VersionsDir(), "8.5")
	writeFiles(t, pinned, "php.exe")

	got := pathCheck(t, f.withPath(pinned).service(), "php_in_path")
	if got.Message.Key != "doctor.php_in_path_pinned" {
		t.Errorf("php_in_path with a pinned version = %+v, want the pinned problem alone", got.Message)
	}
}

func TestComposerInPath_AsksThatTheTerminalFindTheGlobalCommands(t *testing.T) {
	t.Parallel()

	f, _ := globalMachine(t, "pint.bat", "laravel.bat")
	bin, launcher := f.home.ComposerBinDir(), f.home.BinDir()
	composer := filepath.Join(launcher, "composer.exe")
	other := writeFiles(t, filepath.Join(filepath.Dir(f.home.Root()), "ComposerSetup", "bin"), "composer.bat")[0]

	ok := Result{ID: "composer_in_path", Status: StatusOK, Message: say("composer_in_path_ok", composer)}
	missing := func(step string) Result {
		return Result{
			ID: "composer_in_path", Status: StatusProblem, Items: []string{bin},
			Message: say("composer_in_path_global", "laravel", bin),
			Hint:    say("composer_in_path_global_" + step),
		}
	}

	tests := []struct {
		name     string
		path     string
		userPath string
		want     Result
	}{
		{name: "found", path: pathOf(launcher, bin), want: ok},
		{name: "other_case_and_trailing_slash", path: pathOf(launcher, strings.ToUpper(bin)+`\`), want: ok},
		{name: "in_the_user_path_alone", path: launcher, userPath: pathOf(launcher, bin), want: missing("new_terminal")},
		{name: "in_neither", path: launcher, userPath: launcher, want: missing("setup")},
		{
			name: "another_composer_first", path: pathOf(filepath.Dir(other), launcher),
			want: Result{
				ID: "composer_in_path", Status: StatusProblem, Items: []string{other},
				Message: say("composer_in_path_other", other),
				Hint:    say("composer_in_path_other_hint"),
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			g := f.withPath(tc.path)
			key := platformtest.NewUserEnvKey(t)
			key.Set("Path", tc.userPath)
			g.options.UserEnvKey = key.Subkey

			if diff := cmp.Diff(tc.want, pathCheck(t, g.service(), "composer_in_path"), ignoringTheScreen()); diff != "" {
				t.Errorf("composer_in_path over PATH %q (-want +got):\n%s", tc.path, diff)
			}
		})
	}
}

func TestComposerInPath_WithoutGlobalCommandsAsksNothingMore(t *testing.T) {
	t.Parallel()

	f, _ := globalMachine(t)

	got := pathCheck(t, f.withPath(f.home.BinDir()).service(), "composer_in_path")
	if got.Status != StatusOK {
		t.Errorf("composer_in_path without global commands = %+v, want ok", got)
	}
}
