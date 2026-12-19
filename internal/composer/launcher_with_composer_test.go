package composer

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/home"
)

// phpvBinary is the content of the phpv binary that the tests of this file
// copy as the launcher.
const phpvBinary = "the phpv binary"

// textOrNone returns the content of the file at path, and "" when the file
// is not there.
func textOrNone(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}

	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return string(data)
}

// assertNoBin fails when the bin folder of h exists: a Service that copies
// no launcher leaves it uncreated.
func assertNoBin(t *testing.T, h home.Home) {
	t.Helper()

	if _, err := os.Lstat(h.BinDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the bin folder after a command that copies no launcher: %v, want it missing", err)
	}
}

// assertNoLauncher fails when bin\composer.exe exists: a copy that failed
// leaves none.
func assertNoLauncher(t *testing.T, h home.Home) {
	t.Helper()

	if _, err := os.Lstat(h.LauncherPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s after a copy that failed: %v, want it missing", h.LauncherPath(), err)
	}
}

// updatable returns a home with an active PHP and a composer.phar that
// prints version, and a getcomposer.org that lists the stable releases.
func updatable(t *testing.T, version string) (home.Home, *composertest.Server) {
	t.Helper()

	h := newHome(t)

	linkPHP(t, h, "")
	writeScriptPhar(t, h, versionLines(version)...)

	return h, composertest.NewServer(t, stableReleases()...)
}

func TestInstall_CopiesTheLauncherWhenItIsMissing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		phar bool
	}{
		{name: "after_it_downloads_composer_phar", phar: false},
		{name: "when_composer_phar_is_there_already", phar: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
			h := newHome(t)

			if tc.phar {
				writeScriptPhar(t, h, "a phar")
			}

			got, err := newService(h, server.URL).WithLauncher(writeBinary(t, phpvBinary), "v0.1.0").Install(t.Context(), (&announced{}).call)
			if err != nil || got.AlreadyInstalled != tc.phar {
				t.Fatalf("Install() = %+v, %v, want no error and AlreadyInstalled = %v", got, err, tc.phar)
			}

			assertLauncher(t, h, phpvBinary, "v0.1.0")
		})
	}
}

func TestInstall_TheResultWithALauncherIsTheOneWithoutIt(t *testing.T) {
	t.Parallel()

	latest := composertest.Release{Version: "2.11.4"}
	server := composertest.NewServer(t, latest)
	h := newHome(t)

	got, err := newService(h, server.URL).WithLauncher(writeBinary(t, phpvBinary), "v0.1.0").Install(t.Context(), (&announced{}).call)
	if err != nil {
		t.Fatalf("Install() error = %v, want none", err)
	}

	want := InstallResult{Version: "2.11.4", Path: h.ComposerPharPath(), Size: int64(len(latest.Content())), Took: downloadStep}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Install() with a launcher (-want +got):\n%s", diff)
	}
}

func TestInstall_KeepsALauncherThatIsThere(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		version string
	}{
		{name: "of_the_same_version", version: "v0.1.0"},
		{name: "of_another_version", version: "v0.0.9"},
		{name: "without_a_version_file", version: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
			h := newHome(t)

			putLauncher(t, h, "old launcher", tc.version)

			if _, err := newService(h, server.URL).WithLauncher(writeBinary(t, phpvBinary), "v0.1.0").Install(t.Context(), (&announced{}).call); err != nil {
				t.Fatalf("Install() error = %v, want none", err)
			}

			if got := textOrNone(t, h.LauncherPath()); got != "old launcher" {
				t.Errorf("composer.exe = %q, want the launcher that was there", got)
			}

			if got := textOrNone(t, h.LauncherVersionPath()); got != tc.version {
				t.Errorf(".launcher-version = %q, want %q as it was", got, tc.version)
			}
		})
	}
}

func TestInstall_CopiesNoLauncherWithoutOneToCopy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		service func(s *Service) *Service
	}{
		{name: "no_option", service: func(s *Service) *Service { return s }},
		{name: "an_empty_path", service: func(s *Service) *Service { return s.WithLauncher("", "v0.1.0") }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
			h := newHome(t)

			if _, err := tc.service(newService(h, server.URL)).Install(t.Context(), (&announced{}).call); err != nil {
				t.Fatalf("Install() error = %v, want none", err)
			}

			assertNoBin(t, h)
		})
	}
}

func TestInstall_ADownloadThatFailsCopiesNoLauncher(t *testing.T) {
	t.Parallel()

	release := composertest.Release{Version: "2.11.4"}
	server := composertest.NewServer(t, release)
	server.Fail(release.URLPath(), composertest.ServerError)

	h := newHome(t)

	if _, err := newService(h, server.URL).WithLauncher(writeBinary(t, phpvBinary), "v0.1.0").Install(t.Context(), (&announced{}).call); err == nil {
		t.Fatal("Install() with a download that fails = nil, want an error")
	}

	assertNoBin(t, h)
}

func TestInstall_AFailedCopyIsTheErrorOfTheFileAndALaterRunCopiesAgain(t *testing.T) {
	t.Parallel()

	latest := composertest.Release{Version: "2.11.4"}
	server := composertest.NewServer(t, latest)
	h := newHome(t)
	gone := filepath.Join(t.TempDir(), "gone", "phpv.exe")

	_, err := newService(h, server.URL).WithLauncher(gone, "v0.1.0").Install(t.Context(), (&announced{}).call)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Install() with a binary that is gone = %v, want the error of %s", err, gone)
	}

	// composer.phar was in place before the copy failed, and nothing keeps the
	// lock of the phpv folder: the next run finds the file and copies again.
	if content := readPhar(t, h); content != string(latest.Content()) {
		t.Errorf("composer.phar = %q, want the file of 2.11.4: the copy that failed leaves it", content)
	}

	assertNoLauncher(t, h)

	got, err := newService(h, server.URL).WithLauncher(writeBinary(t, phpvBinary), "v0.1.0").Install(t.Context(), (&announced{}).call)
	if err != nil || !got.AlreadyInstalled {
		t.Fatalf("Install() after the failed copy = %+v, %v, want an install that finds composer.phar", got, err)
	}

	assertLauncher(t, h, phpvBinary, "v0.1.0")
}

func TestInstall_ABinThatIsAFileIsTheErrorOfTheFile(t *testing.T) {
	t.Parallel()

	latest := composertest.Release{Version: "2.11.4"}
	server := composertest.NewServer(t, latest)
	h := newHome(t)

	if err := os.MkdirAll(h.Root(), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(h.BinDir(), []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Windows reads a bin that is a file as no folder, so the clean-up passes
	// and the copy fails; Linux and macOS fail the clean-up before any
	// download. Either way the error names bin. That a failed copy keeps
	// composer.phar is the test above.
	_, err := newService(h, server.URL).WithLauncher(writeBinary(t, phpvBinary), "v0.1.0").Install(t.Context(), (&announced{}).call)
	if err == nil || !strings.Contains(err.Error(), h.BinDir()) {
		t.Fatalf("Install() with a bin that is a file = %v, want an error that names %s", err, h.BinDir())
	}
}

func TestUpdate_CopiesTheLauncherWhenItIsMissing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		installed string
		updated   bool
	}{
		{name: "after_it_replaces_composer_phar", installed: "2.10.0", updated: true},
		{name: "when_composer_phar_is_up_to_date", installed: "2.11.4", updated: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, server := updatable(t, tc.installed)

			got, err := newService(h, server.URL).WithLauncher(writeBinary(t, phpvBinary), "v0.1.0").Update(t.Context(), (&announced{}).call)
			if err != nil || got.Updated != tc.updated {
				t.Fatalf("Update() = %+v, %v, want no error and Updated = %v", got, err, tc.updated)
			}

			assertLauncher(t, h, phpvBinary, "v0.1.0")
		})
	}
}

func TestUpdate_KeepsALauncherThatIsThere(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		version string
	}{
		{name: "of_the_same_version", version: "v0.1.0"},
		{name: "of_another_version", version: "v0.0.9"},
		{name: "without_a_version_file", version: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, server := updatable(t, "2.10.0")

			putLauncher(t, h, "old launcher", tc.version)

			if _, err := newService(h, server.URL).WithLauncher(writeBinary(t, phpvBinary), "v0.1.0").Update(t.Context(), (&announced{}).call); err != nil {
				t.Fatalf("Update() error = %v, want none", err)
			}

			if got := textOrNone(t, h.LauncherPath()); got != "old launcher" {
				t.Errorf("composer.exe = %q, want the launcher that was there", got)
			}

			if got := textOrNone(t, h.LauncherVersionPath()); got != tc.version {
				t.Errorf(".launcher-version = %q, want %q as it was", got, tc.version)
			}
		})
	}
}

func TestUpdate_CopiesNoLauncherWhenTheUpdateDoesNotEnd(t *testing.T) {
	t.Parallel()

	t.Run("without_composer_phar", func(t *testing.T) {
		t.Parallel()

		server := composertest.NewServer(t, stableReleases()...)
		h := newHome(t)

		_, err := newService(h, server.URL).WithLauncher(writeBinary(t, phpvBinary), "v0.1.0").Update(t.Context(), (&announced{}).call)
		if !errors.Is(err, ErrNotInstalled) {
			t.Fatalf("Update() without composer.phar = %v, want ErrNotInstalled", err)
		}

		assertNoBin(t, h)
	})

	t.Run("a_download_that_fails", func(t *testing.T) {
		t.Parallel()

		h, server := updatable(t, "2.10.0")
		server.Fail(stableReleases()[1].URLPath(), composertest.ServerError)

		if _, err := newService(h, server.URL).WithLauncher(writeBinary(t, phpvBinary), "v0.1.0").Update(t.Context(), (&announced{}).call); err == nil {
			t.Fatal("Update() with a download that fails = nil, want an error")
		}

		assertNoBin(t, h)
	})
}

func TestUpdate_AFailedCopyIsTheErrorOfTheFileAndKeepsTheUpdate(t *testing.T) {
	t.Parallel()

	h, server := updatable(t, "2.10.0")
	gone := filepath.Join(t.TempDir(), "gone", "phpv.exe")

	_, err := newService(h, server.URL).WithLauncher(gone, "v0.1.0").Update(t.Context(), (&announced{}).call)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Update() with a binary that is gone = %v, want the error of %s", err, gone)
	}

	assertOnlyThePhar(t, h, string(stableReleases()[1].Content()))
	assertNoLauncher(t, h)
}
