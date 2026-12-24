package versions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
)

// threePackages is the composer.json of a Composer with three global
// packages, and the platform requirements that Composer writes beside them.
const threePackages = `{"require": {"php": ">=8.2", "laravel/installer": "^5.0", "phpstan/phpstan": "^2.0", "friendsofphp/php-cs-fixer": "^3.0"}}`

// installComposer writes a Composer in h as phpv install writes it, with the
// composer.json of manifest when it is not empty.
func installComposer(t *testing.T, h home.Home, manifest string) {
	t.Helper()

	writePhar(t, h, "phar")

	if manifest != "" {
		writeFile(t, filepath.Join(h.ComposerDir(), "composer.json"), manifest)
	}

	if err := os.MkdirAll(h.BinDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	writeFile(t, h.LauncherPath(), "launcher")
	writeFile(t, h.LauncherVersionPath(), "v0.1.0")
}

// composerUninstallScene returns the scene of a phpv folder whose Composer has
// the global packages of manifest: the machine of the approved screen
// uninstall-composer when it is threePackages.
func composerUninstallScene(manifest string) func(t *testing.T) scene {
	return func(t *testing.T) scene {
		t.Helper()

		h := newFolder(t, nil)
		installComposer(t, h, manifest)

		return scene{service: serviceOf(h, Options{ProductVersion: readPatch})}
	}
}

func TestScreens_UninstallComposer(t *testing.T) {
	t.Parallel()

	assertScreen(t, "uninstall-composer", composerUninstallScene(threePackages), "uninstall", "composer")
}

// keptScene is composerUninstallScene over a Composer that holds the
// credentials of the user in each of files.
func keptScene(manifest string, files ...string) func(t *testing.T) scene {
	return func(t *testing.T) scene {
		t.Helper()

		h := newFolder(t, nil)
		installComposer(t, h, manifest)

		for _, name := range files {
			writeFile(t, filepath.Join(h.ComposerDir(), name), "invented token")
		}

		return scene{service: serviceOf(h, Options{ProductVersion: readPatch})}
	}
}

func TestScreens_UninstallComposerKept(t *testing.T) {
	t.Parallel()

	assertScreen(t, "uninstall-composer-kept", keptScene(threePackages, "auth.json", "config.json"), "uninstall", "composer")
}

func TestCommands_UninstallComposerSaysTheOneFileItKept(t *testing.T) {
	t.Parallel()

	assertLooks(t, keptScene("", "auth.json"), "uninstall", "composer")
}

func TestCommands_UninstallComposerListsTheFilesItKeptInTheDocument(t *testing.T) {
	t.Parallel()

	got := runCommand(t, i18n.English, keptScene("", "auth.json", "config.json")(t).service, "uninstall", "composer", "--json")
	want := map[string]any{"global_packages": []any{}, "kept": []any{"auth.json", "config.json"}}
	if diff := cmp.Diff(want, decodeJSON(t, got)); diff != "" || got.stderr != "" || got.code != 0 {
		t.Errorf("phpv uninstall composer --json = exit %d, stderr %q, (-want +got):\n%s", got.code, got.stderr, diff)
	}
}

func TestCommands_UninstallComposerSaysHowManyGlobalPackagesLeftWithIt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		manifest string
	}{
		{name: "no_composer_json"},
		{name: "one_package", manifest: `{"require": {"php": ">=8.2", "laravel/installer": "^5.0"}}`},
		{name: "only_the_platform", manifest: `{"require": {"php": ">=8.2"}}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertLooks(t, composerUninstallScene(tc.manifest), "uninstall", "composer")
		})
	}
}

func TestCommands_UninstallComposerRemovesItsLauncherAndItsFolder(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	installComposer(t, h, threePackages)

	got := runCommand(t, i18n.English, serviceOf(h, Options{ProductVersion: readPatch}), "uninstall", "composer", "--json")

	want := map[string]any{"global_packages": []any{"laravel/installer", "phpstan/phpstan", "friendsofphp/php-cs-fixer"}, "kept": []any{}}
	if diff := cmp.Diff(want, decodeJSON(t, got)); diff != "" || got.stderr != "" || got.code != 0 {
		t.Errorf("phpv uninstall composer --json = exit %d, stderr %q, (-want +got):\n%s", got.code, got.stderr, diff)
	}

	for _, path := range []string{h.ComposerDir(), h.LauncherPath(), h.LauncherVersionPath()} {
		if _, err := os.Lstat(path); err == nil {
			t.Errorf("%s exists after phpv uninstall composer, want it removed", path)
		}
	}

	if _, err := os.Stat(h.BinDir()); err != nil {
		t.Errorf("bin after phpv uninstall composer: %v, want the folder to stay", err)
	}
}

func TestCommands_UninstallComposerWithoutAFileOfPackagesPrintsAnEmptyList(t *testing.T) {
	t.Parallel()

	got := runCommand(t, i18n.English, composerUninstallScene("")(t).service, "uninstall", "composer", "--json")
	want := map[string]any{"global_packages": []any{}, "kept": []any{}}
	if diff := cmp.Diff(want, decodeJSON(t, got)); diff != "" || got.stderr != "" || got.code != 0 {
		t.Errorf("phpv uninstall composer --json = exit %d, stderr %q, (-want +got):\n%s", got.code, got.stderr, diff)
	}
}

func TestCommands_UninstallComposerRemovesTheLauncherThatHasNoFolderBesideIt(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	installComposer(t, h, "")

	if err := os.RemoveAll(h.ComposerDir()); err != nil {
		t.Fatal(err)
	}

	got := runCommand(t, i18n.English, serviceOf(h, Options{ProductVersion: readPatch}), "uninstall", "composer")
	if got.code != 0 || got.stderr != "" || !strings.Contains(got.stdout, "Composer removed.") {
		t.Errorf("phpv uninstall composer with only the launcher = exit %d, stdout %q, stderr %q, want exit 0 and Composer removed", got.code, got.stdout, got.stderr)
	}

	if _, err := os.Lstat(h.LauncherPath()); err == nil {
		t.Errorf("%s exists after phpv uninstall composer, want it removed", h.LauncherPath())
	}
}

func TestCommands_UninstallComposerThatIsNotInstalledSaysSoAndChangesNothing(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})
	activate(t, h, "8.5")

	english := runCommand(t, i18n.English, serviceOf(h, Options{ProductVersion: readPatch}), "uninstall", "composer", "--json")
	if body := decodeError(t, english); english.code != 1 || body.Code != "composer_not_installed" || !strings.Contains(body.Hint, "phpv install composer") {
		t.Errorf("phpv uninstall composer without Composer = exit %d, error %+v, want exit 1, composer_not_installed and the hint to install it", english.code, body)
	}

	spanish := runCommand(t, "es", serviceOf(h, Options{ProductVersion: readPatch}), "uninstall", "composer")
	if spanish.code != 1 || !strings.Contains(spanish.stderr, "Composer no está instalado") || spanish.stdout != "" {
		t.Errorf("phpv uninstall composer without Composer in Spanish = exit %d, stdout %q, stderr %q, want exit 1 and the error in Spanish", spanish.code, spanish.stdout, spanish.stderr)
	}

	entries, err := os.ReadDir(h.Root())
	if err != nil {
		t.Fatal(err)
	}

	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	if diff := cmp.Diff([]string{".lock", "current", "versions"}, names); diff != "" {
		t.Errorf("entries of the phpv folder after a refused phpv uninstall composer (-want +got):\n%s", diff)
	}
}

func TestCommands_UninstallTakesComposerExactlyAndNothingElseThatIsNoVersion(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	installComposer(t, h, threePackages)

	service := serviceOf(h, Options{ProductVersion: readPatch})

	tests := []struct {
		name string
		args []string
		code string
	}{
		{name: "another_case", args: []string{"uninstall", "Composer"}, code: "version_invalid"},
		{name: "another_word", args: []string{"uninstall", "composer.phar"}, code: "version_invalid"},
		{name: "composer_and_a_version", args: []string{"uninstall", "composer", "8.5"}, code: "usage"},
		{name: "no_argument", args: []string{"uninstall"}, code: "usage"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runCommand(t, i18n.English, service, append(tc.args, "--json")...)
			if body := decodeError(t, got); got.code != 2 || body.Code != tc.code || body.Hint == "" {
				t.Errorf("phpv %v = exit %d, error %+v, want exit 2 and code %s", tc.args, got.code, body, tc.code)
			}
		})
	}

	if _, err := os.Stat(h.ComposerPharPath()); err != nil {
		t.Errorf("composer.phar after a bad usage of phpv uninstall: %v, want it in place", err)
	}
}

func TestCommands_UninstallComposerStopsWhenThePhpvFolderIsUnknown(t *testing.T) {
	t.Parallel()

	service := func() (*Service, error) { return nil, os.ErrInvalid }

	if got := runCommand(t, i18n.English, service, "uninstall", "composer"); got.code != 1 || got.stdout != "" {
		t.Errorf("phpv uninstall composer without a phpv folder = exit %d, stdout %q, want exit 1 and nothing on stdout", got.code, got.stdout)
	}
}
