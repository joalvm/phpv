package composer

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/home"
)

// installedFolder writes a Composer in h, with its launcher, the file that
// names the version of the launcher, and a global composer.json that
// requires manifest, as Composer writes it. Beside them it writes what
// uninstall leaves: phpv.exe in bin, a layer, and a folder that stands for
// %APPDATA%\Composer, whose path it returns.
func installedFolder(t *testing.T, h home.Home, manifest string) (appData string) {
	t.Helper()

	for _, dir := range []string{h.BinDir(), h.ConfigDir(), h.ComposerBinDir()} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	files := map[string]string{
		h.LauncherPath():                                 "launcher",
		h.LauncherVersionPath():                          "v0.1.0",
		filepath.Join(h.BinDir(), "phpv.exe"):            "phpv",
		h.GlobalLayerPath():                              "layer",
		h.ComposerPharPath():                             "phar",
		filepath.Join(h.ComposerBinDir(), "laravel.bat"): "laravel",
	}

	if manifest != "" {
		files[filepath.Join(h.ComposerDir(), manifestFile)] = manifest
	}

	appData = filepath.Join(t.TempDir(), "AppData", "Composer")
	files[filepath.Join(appData, manifestFile)] = `{"require": {"other/tool": "^1"}}`

	for path, content := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return appData
}

// entries returns the names in dir, sorted.
func entries(t *testing.T, dir string) []string {
	t.Helper()

	found, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	names := []string{}
	for _, entry := range found {
		names = append(names, entry.Name())
	}

	return names
}

func TestUninstall_RemovesComposerItsLauncherAndItsGlobalPackages(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	appData := installedFolder(t, h, `{"require": {"php": ">=8.2", "laravel/installer": "^5", "phpstan/phpstan": "^2", "ext-gd": "*"}}`)

	got, err := newService(h, "").Uninstall(t.Context())
	if err != nil {
		t.Fatalf("Uninstall() error = %v, want none", err)
	}

	if diff := cmp.Diff(UninstallResult{GlobalPackages: []string{"laravel/installer", "phpstan/phpstan"}, Kept: []string{}}, got); diff != "" {
		t.Errorf("Uninstall() (-want +got):\n%s", diff)
	}

	// Composer is gone, and the rest of the phpv folder is as it was.
	if diff := cmp.Diff([]string{".lock", "bin", "config"}, entries(t, h.Root())); diff != "" {
		t.Errorf("entries of the phpv folder after Uninstall() (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]string{"phpv.exe"}, entries(t, h.BinDir())); diff != "" {
		t.Errorf("entries of bin after Uninstall() (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]string{"global.toml"}, entries(t, h.ConfigDir())); diff != "" {
		t.Errorf("entries of config after Uninstall() (-want +got):\n%s", diff)
	}

	// The folder that Composer-Setup would use is nobody's but its owner's.
	if diff := cmp.Diff([]string{manifestFile}, entries(t, appData)); diff != "" {
		t.Errorf("entries of the folder outside the phpv folder after Uninstall() (-want +got):\n%s", diff)
	}
}

func TestUninstall_ReportsNoGlobalPackagesAsAnEmptyList(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		manifest string
	}{
		{name: "no_composer_json"},
		{name: "only_the_platform", manifest: `{"require": {"php": ">=8.2"}}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newHome(t)
			installedFolder(t, h, tc.manifest)

			got, err := newService(h, "").Uninstall(t.Context())
			if err != nil {
				t.Fatalf("Uninstall() error = %v, want none", err)
			}

			document, err := json.Marshal(got)
			if err != nil || string(document) != `{"global_packages":[],"kept":[]}` {
				t.Errorf("json.Marshal(Uninstall()) = %s, %v, want %s", document, err, `{"global_packages":[],"kept":[]}`)
			}
		})
	}
}

func TestUninstall_RemovesTheLauncherThatHasNoFolderBesideIt(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	installedFolder(t, h, "")

	if err := os.RemoveAll(h.ComposerDir()); err != nil {
		t.Fatal(err)
	}

	got, err := newService(h, "").Uninstall(t.Context())
	if err != nil || len(got.GlobalPackages) != 0 {
		t.Fatalf("Uninstall() with only bin\\composer.exe = %+v, %v, want no package and no error", got, err)
	}

	if diff := cmp.Diff([]string{"phpv.exe"}, entries(t, h.BinDir())); diff != "" {
		t.Errorf("entries of bin after Uninstall() (-want +got):\n%s", diff)
	}
}

func TestUninstall_RemovesTheFolderThatHasNoLauncherBesideIt(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	installedFolder(t, h, `{"require": {"laravel/installer": "^5"}}`)

	if err := os.Remove(h.LauncherPath()); err != nil {
		t.Fatal(err)
	}

	got, err := newService(h, "").Uninstall(t.Context())
	if err != nil || len(got.GlobalPackages) != 1 {
		t.Fatalf("Uninstall() with only the folder composer = %+v, %v, want its one package and no error", got, err)
	}

	if diff := cmp.Diff([]string{".lock", "bin", "config"}, entries(t, h.Root())); diff != "" {
		t.Errorf("entries of the phpv folder after Uninstall() (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]string{"phpv.exe"}, entries(t, h.BinDir())); diff != "" {
		t.Errorf("entries of bin after Uninstall() (-want +got):\n%s", diff)
	}
}

func TestUninstall_WithoutComposerIsNotInstalledAndChangesNothing(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	installedFolder(t, h, "")

	for _, path := range []string{h.ComposerDir(), h.LauncherPath()} {
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
	}

	_, err := newService(h, "").Uninstall(t.Context())
	if !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("Uninstall() without Composer error = %v, want ErrNotInstalled", err)
	}

	// The file of the launcher version is the launcher's to remove, and the
	// launcher is not there: nothing is touched.
	if diff := cmp.Diff([]string{".launcher-version", "phpv.exe"}, entries(t, h.BinDir())); diff != "" {
		t.Errorf("entries of bin after a refused Uninstall() (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]string{".lock", "bin", "config"}, entries(t, h.Root())); diff != "" {
		t.Errorf("entries of the phpv folder after a refused Uninstall() (-want +got):\n%s", diff)
	}
}

func TestUninstall_RemovesWhatEarlierRunsLeftAside(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	installedFolder(t, h, "")

	for _, path := range []string{filepath.Join(h.BinDir(), ".old-composer.exe-AAAAAA"), filepath.Join(h.Root(), ".old-composer-AAAAAA", "composer.phar")} {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte("left"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := newService(h, "").Uninstall(t.Context()); err != nil {
		t.Fatalf("Uninstall() error = %v, want none", err)
	}

	if diff := cmp.Diff([]string{".lock", "bin", "config"}, entries(t, h.Root())); diff != "" {
		t.Errorf("entries of the phpv folder after Uninstall() (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]string{"phpv.exe"}, entries(t, h.BinDir())); diff != "" {
		t.Errorf("entries of bin after Uninstall() (-want +got):\n%s", diff)
	}
}

func TestUninstall_ReportsTheLockAnotherPhpvHolds(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	installedFolder(t, h, "")

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := holder.Release(); err != nil {
			t.Error(err)
		}
	})

	_, err = newService(h, "").Uninstall(t.Context())
	if locked, ok := errors.AsType[*home.LockedError](err); !ok || locked.Path != h.LockPath() {
		t.Errorf("Uninstall() error = %v, want a *home.LockedError of %s", err, h.LockPath())
	}

	if _, statErr := os.Stat(h.ComposerPharPath()); statErr != nil {
		t.Errorf("composer.phar after a locked Uninstall(): %v, want it in place", statErr)
	}
}

func TestRunningError_NamesTheCauseOfTheRefusal(t *testing.T) {
	t.Parallel()

	cause := errors.New("access denied")
	err := &runningError{err: cause}

	if !errors.Is(err, cause) || !strings.Contains(err.Error(), cause.Error()) {
		t.Errorf("runningError = %q, want it to name %q and to match it", err.Error(), cause)
	}
}

// writeCredentials writes each of names in the folder of Composer of h, with a
// text that stands for a token.
func writeCredentials(t *testing.T, h home.Home, names ...string) {
	t.Helper()

	if err := os.MkdirAll(h.ComposerDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	for _, name := range names {
		if err := os.WriteFile(filepath.Join(h.ComposerDir(), name), []byte("invented "+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// assertCredentials checks that the folder of Composer of h holds names, each
// as writeCredentials wrote it, and nothing else.
func assertCredentials(t *testing.T, h home.Home, names ...string) {
	t.Helper()

	if diff := cmp.Diff(names, entries(t, h.ComposerDir())); diff != "" {
		t.Errorf("entries of the folder composer (-want +got):\n%s", diff)
	}

	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(h.ComposerDir(), name))
		if err != nil || string(data) != "invented "+name {
			t.Errorf("%s = %q, %v, want it as it was", name, data, err)
		}
	}
}

func TestUninstall_KeepsTheCredentialsAndNamesThem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files []string
		want  string
	}{
		{name: "both", files: []string{"auth.json", "config.json"}, want: `{"global_packages":[],"kept":["auth.json","config.json"]}`},
		{name: "one", files: []string{"auth.json"}, want: `{"global_packages":[],"kept":["auth.json"]}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newHome(t)
			installedFolder(t, h, "")
			writeCredentials(t, h, tc.files...)

			got, err := newService(h, "").Uninstall(t.Context())
			if err != nil {
				t.Fatalf("Uninstall() error = %v, want none", err)
			}

			document, err := json.Marshal(got)
			if err != nil || string(document) != tc.want {
				t.Errorf("json.Marshal(Uninstall()) = %s, %v, want %s", document, err, tc.want)
			}

			assertCredentials(t, h, tc.files...)

			// What is left is the credentials alone: there is no Composer to
			// remove again.
			if _, err := newService(h, "").Uninstall(t.Context()); !errors.Is(err, ErrNotInstalled) {
				t.Errorf("a second Uninstall() error = %v, want ErrNotInstalled", err)
			}

			assertCredentials(t, h, tc.files...)
		})
	}
}

func TestUninstall_RemovesWhatStayedWithoutComposerPhar(t *testing.T) {
	t.Parallel()

	for _, left := range []string{filepath.Join("vendor", "autoload.php"), manifestFile, "composer.lock"} {
		t.Run(filepath.Base(left), func(t *testing.T) {
			t.Parallel()

			h := newHome(t)
			writeCredentials(t, h, "auth.json")

			path := filepath.Join(h.ComposerDir(), left)
			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}

			if _, err := newService(h, "").Uninstall(t.Context()); err != nil {
				t.Fatalf("Uninstall() with only %s error = %v, want none", left, err)
			}

			assertCredentials(t, h, "auth.json")
		})
	}
}

func TestComposer_WithOnlyTheCredentialsItIsNotInstalled(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	writeCredentials(t, h, "auth.json")

	s := newService(h, unreachable)

	if present, err := s.Present(); err != nil || present {
		t.Errorf("Present() = %v, %v, want false", present, err)
	}

	if status, err := s.Status(t.Context()); err != nil || status != (Status{}) {
		t.Errorf("Status() = %+v, %v, want the zero Status", status, err)
	}

	if _, err := s.Update(t.Context(), (&announced{}).call); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("Update() error = %v, want ErrNotInstalled", err)
	}

	if _, err := s.Uninstall(t.Context()); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("Uninstall() error = %v, want ErrNotInstalled", err)
	}

	assertCredentials(t, h, "auth.json")
}

func TestInstall_AfterUninstallFindsTheSameCredentials(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	h := newHome(t)
	installedFolder(t, h, "")
	writeCredentials(t, h, "auth.json")

	s := newService(h, server.URL)

	if _, err := s.Uninstall(t.Context()); err != nil {
		t.Fatalf("Uninstall() error = %v, want none", err)
	}

	got, err := s.Install(t.Context(), (&announced{}).call)
	if err != nil || got.AlreadyInstalled {
		t.Fatalf("Install() after Uninstall() = %+v, %v, want Composer installed anew", got, err)
	}

	if diff := cmp.Diff([]string{"auth.json", "composer.phar"}, entries(t, h.ComposerDir())); diff != "" {
		t.Errorf("entries of the folder composer (-want +got):\n%s", diff)
	}

	if data, err := os.ReadFile(filepath.Join(h.ComposerDir(), "auth.json")); err != nil || string(data) != "invented auth.json" {
		t.Errorf("auth.json after installing again = %q, %v, want it as it was", data, err)
	}
}
