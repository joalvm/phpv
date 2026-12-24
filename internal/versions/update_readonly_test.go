package versions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// installedFolder returns a phpv folder where 8.4.15 and 8.5.12 were
// installed, each with the php.ini that phpv generated, and a Service that
// updates it from a fake downloads.php.net that publishes builds.
func installedFolder(t *testing.T, builds ...phpbuildtest.Build) (home.Home, *Service) {
	t.Helper()

	h := newFolder(t, nil)
	old := phpbuildtest.NewServer(t, fakeBuild(t, "8.4.15", "", commonDLLs()), fakeBuild(t, "8.5.12", "", commonDLLs()))

	for _, minor := range []string{"8.4", "8.5"} {
		installOK(t, installer(h, old), minor)
	}

	return h, installer(h, phpbuildtest.NewServer(t, builds...))
}

// iniOf returns the path of the php.ini of minor in h.
func iniOf(h home.Home, minor string) string {
	return filepath.Join(h.VersionsDir(), minor, "php.ini")
}

// assertReadOnly fails unless err is a *home.ReadOnlyError that names path.
func assertReadOnly(t *testing.T, err error, path string) {
	t.Helper()

	if readOnly, ok := errors.AsType[*home.ReadOnlyError](err); !ok || readOnly.Path != path {
		t.Errorf("error = %v, want a *home.ReadOnlyError for %s", err, path)
	}
}

func TestUpdate_StopsBeforeAnyDownloadOnAReadOnlyPHPIni(t *testing.T) {
	t.Parallel()

	tests := map[string]updateOptions{
		"every_version":        {},
		"every_version_forced": {force: true},
		"one_version":          {minor: "8.5"},
		"one_version_forced":   {minor: "8.5", force: true},
	}

	for name, opts := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h, s := installedFolder(t, latestBuilds(t)...)
			ini := iniOf(h, "8.5")
			platformtest.ReadOnly(t, ini)

			before := readText(t, ini)
			opts.steps = noDownload(t)

			_, err := s.update(t.Context(), opts)

			assertReadOnly(t, err, ini)
			assertPatch(t, h, "8.4", "8.4.15")
			assertPatch(t, h, "8.5", "8.5.12")
			assertNothingLeft(t, h)

			if got := readText(t, ini); got != before {
				t.Errorf("the php.ini of 8.5 after the update = %q, want %q", got, before)
			}
		})
	}
}

// protectWhileDownloading returns the steps of an update that set the
// read-only attribute of ini once the download of 8.5 starts, after the
// check that runs before every download.
func protectWhileDownloading(t *testing.T, ini string) steps {
	t.Helper()

	return hearing(func(url, _ string) error {
		if strings.Contains(url, "8.5.13") {
			platformtest.ReadOnly(t, ini)
		}

		return nil
	})
}

func TestUpdate_FailsAVersionWhosePHPIniTurnsReadOnlyWhileItDownloads(t *testing.T) {
	t.Parallel()

	h, s := installedFolder(t, latestBuilds(t)...)
	ini := iniOf(h, "8.5")

	got := updateOK(t, s, updateOptions{force: true, steps: protectWhileDownloading(t, ini)})

	if statuses := []string{got.Versions[0].Status, got.Versions[1].Status}; !cmp.Equal(statuses, []string{statusUpdated, statusFailed}) {
		t.Errorf("update = %q for 8.4 and 8.5, want 8.4 updated and 8.5 failed", statuses)
	}

	assertReadOnly(t, got.Versions[1].err, ini)
	assertPatch(t, h, "8.5", "8.5.12")
	assertNothingLeft(t, h)
}

func TestUpdate_OfOneVersionStopsOnAPHPIniThatTurnsReadOnlyWhileItDownloads(t *testing.T) {
	t.Parallel()

	h, s := installedFolder(t, latestBuilds(t)...)
	ini := iniOf(h, "8.5")

	_, err := s.update(t.Context(), updateOptions{minor: "8.5", steps: protectWhileDownloading(t, ini), offerRuntime: noOffer(t)})

	assertReadOnly(t, err, ini)
	assertPatch(t, h, "8.5", "8.5.12")
	assertNothingLeft(t, h)
}

func TestUpdate_IgnoresTheReadOnlyPHPIniOfAVersionThatIsUpToDate(t *testing.T) {
	t.Parallel()

	builds := latestBuilds(t)
	builds[1] = fakeBuild(t, "8.5.12", "", commonDLLs())

	h, s := installedFolder(t, builds...)
	platformtest.ReadOnly(t, iniOf(h, "8.5"))

	updateOK(t, s, updateOptions{})
	assertPatch(t, h, "8.4", "8.4.16")
}

func TestUpdate_RepairsADamagedVersionWhosePHPIniIsReadOnly(t *testing.T) {
	t.Parallel()

	h, s := installedFolder(t, latestBuilds(t)...)
	platformtest.ReadOnly(t, iniOf(h, "8.4"))

	if err := os.Remove(filepath.Join(h.VersionsDir(), "8.4", "php.exe")); err != nil {
		t.Fatal(err)
	}

	got := updateOK(t, s, updateOptions{minor: "8.4"})

	if len(got.Versions) != 1 || !got.Versions[0].Repaired {
		t.Errorf("update 8.4 = %+v, want 8.4 repaired", got.Versions)
	}

	assertPatch(t, h, "8.4", "8.4.16")
}
