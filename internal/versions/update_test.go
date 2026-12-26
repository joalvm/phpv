package versions

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// latestBuilds returns the latest builds of 8.4 and 8.5 that the fake
// downloads.php.net of the update tests publishes.
func latestBuilds(t *testing.T) []phpbuildtest.Build {
	t.Helper()

	return []phpbuildtest.Build{fakeBuild(t, "8.4.16", "", commonDLLs()), fakeBuild(t, "8.5.13", "", commonDLLs())}
}

// outdatedFolder returns a phpv folder where 8.4.15 and 8.5.12 are
// installed, 8.5 is active, and the global layer turns curl on, and the
// Service of that folder, which updates from a fake downloads.php.net
// that publishes builds.
func outdatedFolder(t *testing.T, builds ...phpbuildtest.Build) (home.Home, *Service, *phpbuildtest.Server) {
	t.Helper()

	h := newFolder(t, map[string]string{"8.4": "8.4.15", "8.5": "8.5.12"})
	activate(t, h, "8.5")
	writeGlobalLayer(t, h, "[extensions]\ncurl = true\n")

	server := phpbuildtest.NewServer(t, builds...)

	return h, installer(h, server), server
}

// writeGlobalLayer writes text as the global layer of h.
func writeGlobalLayer(t *testing.T, h home.Home, text string) {
	t.Helper()

	if err := os.MkdirAll(h.ConfigDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	writeFile(t, h.GlobalLayerPath(), text)
}

// recordURLs returns the steps of an update that record each URL in urls.
func recordURLs(urls *[]string) steps {
	return hearing(func(url, _ string) error {
		*urls = append(*urls, url)

		return nil
	})
}

// updateOK runs update with opts and stops the test when it fails.
func updateOK(t *testing.T, s *Service, opts updateOptions) updateResult {
	t.Helper()

	if opts.steps == nil {
		opts.steps = quiet{}
	}

	if opts.offerRuntime == nil {
		opts.offerRuntime = noOffer(t)
	}

	result, err := s.update(t.Context(), opts)
	if err != nil {
		t.Fatalf("update(%+v) error = %v", opts, err)
	}

	return result
}

// assertResult compares the versions of an update result with want. The
// VC++ runtime of the result has tests of its own.
// The URL that served each build changes with the port of the fake
// server, so the tests of the sources check it on their own.
func assertResult(t *testing.T, got, want updateResult) {
	t.Helper()

	opts := cmp.Options{
		cmp.AllowUnexported(versionUpdate{}, vcRuntimeResult{}, composerUpdateResult{}),
		cmpopts.EquateEmpty(),
		cmpopts.IgnoreFields(updateResult{}, "VCRuntime"),
		cmpopts.IgnoreFields(versionUpdate{}, "Source", "err"),
	}

	if diff := cmp.Diff(want, got, opts); diff != "" {
		t.Errorf("update (-want +got):\n%s", diff)
	}
}

// assertPatch fails unless minor is installed in h with patch.
func assertPatch(t *testing.T, h home.Home, minor, patch string) {
	t.Helper()

	dir := filepath.Join(h.VersionsDir(), minor)
	if got, err := readPatch(filepath.Join(dir, "php.exe")); err != nil || got != patch {
		t.Errorf("the patch of %s = %q, %v, want %q", minor, got, err, patch)
	}
}

func TestUpdate_MovesEveryVersionToItsLatestPatch(t *testing.T) {
	t.Parallel()

	builds := latestBuilds(t)
	h, s, server := outdatedFolder(t, builds...)

	var urls []string

	got := updateOK(t, s, updateOptions{steps: recordURLs(&urls)})
	assertResult(t, got, updateResult{Versions: []versionUpdate{
		{Minor: "8.4", From: "8.4.15", To: "8.4.16", Status: statusUpdated},
		{Minor: "8.5", From: "8.5.12", To: "8.5.13", Status: statusUpdated},
	}})

	// The versions update from the oldest to the newest, as the result has
	// them.
	if want := []string{server.URL + builds[0].Path(), server.URL + builds[1].Path()}; !cmp.Equal(urls, want) {
		t.Errorf("update downloads %q, want %q", urls, want)
	}

	if sources := []string{got.Versions[0].Source, got.Versions[1].Source}; !cmp.Equal(sources, urls) {
		t.Errorf("update gives the sources %q, want %q", sources, urls)
	}

	for _, minor := range []string{"8.4", "8.5"} {
		dir := filepath.Join(h.VersionsDir(), minor)
		ini := readText(t, filepath.Join(dir, "php.ini"))

		if !strings.Contains(ini, "\nextension=php_curl.dll\n") || !strings.Contains(ini, `extension_dir = "ext"`) {
			t.Errorf("the php.ini of %s after update lacks curl or its extension_dir:\n%s", minor, ini)
		}
	}

	assertPatch(t, h, "8.4", "8.4.16")
	assertPatch(t, h, "8.5", "8.5.13")
	assertCurrent(t, h, "8.5")
	assertNothingLeft(t, h)
}

func TestUpdate_OfOneVersionLeavesTheOthers(t *testing.T) {
	t.Parallel()

	h, s, _ := outdatedFolder(t, latestBuilds(t)...)

	got := updateOK(t, s, updateOptions{minor: "8.4"})
	assertResult(t, got, updateResult{Versions: []versionUpdate{{Minor: "8.4", From: "8.4.15", To: "8.4.16", Status: statusUpdated}}})
	assertPatch(t, h, "8.4", "8.4.16")
	assertPatch(t, h, "8.5", "8.5.12")
}

func TestUpdate_LeavesAVersionWithoutANewerPatch(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "", "9.0": "9.0.1"})
	writeFile(t, filepath.Join(h.VersionsDir(), "8.4", "php.ini"), "; my own php.ini\n")

	builds := latestBuilds(t)

	var urls []string

	server := phpbuildtest.NewServer(t, builds...)
	got := updateOK(t, installer(h, server), updateOptions{steps: recordURLs(&urls)})

	// 8.4 has the latest patch, and its php.ini, edited by hand, stops
	// nothing. Nothing publishes 9.0. The patch of 8.5 cannot be read, so
	// it can only get better.
	assertResult(t, got, updateResult{Versions: []versionUpdate{
		{Minor: "8.4", From: "8.4.16", To: "8.4.16", Status: statusCurrent},
		{Minor: "8.5", From: "", To: "8.5.13", Status: statusUpdated},
		{Minor: "9.0", From: "9.0.1", To: "9.0.1", Status: statusCurrent},
	}})

	if want := []string{server.URL + builds[1].Path()}; !cmp.Equal(urls, want) {
		t.Errorf("update downloads %q, want %q", urls, want)
	}

	if ini := readText(t, filepath.Join(h.VersionsDir(), "8.4", "php.ini")); ini != "; my own php.ini\n" {
		t.Errorf("update rewrote the php.ini of 8.4, which is up to date: %q", ini)
	}
}

func TestUpdate_KeepsTheDLLsAddedByHandThatTheNewBuildLacks(t *testing.T) {
	t.Parallel()

	builds := latestBuilds(t)
	h, s, _ := outdatedFolder(t, builds...)
	ext := filepath.Join(h.VersionsDir(), "8.5", "ext")

	if err := os.MkdirAll(ext, 0o750); err != nil {
		t.Fatal(err)
	}

	xdebug := platformtest.PE{Exports: []string{"zend_extension_entry"}}
	platformtest.WritePE(t, filepath.Join(ext, "php_xdebug.dll"), xdebug)
	writeFile(t, filepath.Join(ext, "php_curl.dll"), "the curl of 8.5.12")
	writeFile(t, filepath.Join(ext, "notes.txt"), "no DLL")
	writeLayer(t, h, "8.5", "[extensions]\nxdebug = true\n")

	updateOK(t, s, updateOptions{minor: "8.5"})

	newExt := filepath.Join(h.VersionsDir(), "8.5", "ext")
	if got := readText(t, filepath.Join(newExt, "php_xdebug.dll")); got != string(xdebug.Bytes("php_xdebug.dll")) {
		t.Errorf("update lost php_xdebug.dll, which the old ext folder held and the new build lacks")
	}

	if got := readText(t, filepath.Join(newExt, "php_curl.dll")); got != string(builds[1].Files["ext/php_curl.dll"]) {
		t.Errorf("update replaced the php_curl.dll of the new build with the old one")
	}

	if _, err := os.Lstat(filepath.Join(newExt, "notes.txt")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("update copied notes.txt, which is no DLL: %v", err)
	}

	if ini := readText(t, filepath.Join(h.VersionsDir(), "8.5", "php.ini")); !strings.Contains(ini, "\nzend_extension=php_xdebug.dll\n") {
		t.Errorf("the php.ini of 8.5 does not load the xdebug added by hand:\n%s", ini)
	}
}

func TestUpdate_StopsBeforeAnyDownloadOnAPHPIniEditedByHandUntilForced(t *testing.T) {
	t.Parallel()

	h, s, _ := outdatedFolder(t, latestBuilds(t)...)
	ini := filepath.Join(h.VersionsDir(), "8.5", "php.ini")
	writeFile(t, ini, "; my own php.ini\n")

	_, err := s.update(t.Context(), updateOptions{steps: noDownload(t)})

	edited, ok := errors.AsType[*phpini.EditedError](err)
	if want := []phpini.EditedFile{{Version: "8.5", Path: ini}}; !ok || !cmp.Equal(edited.Files, want) {
		t.Fatalf("update with an edited php.ini of 8.5 error = %v, want a *phpini.EditedError of %v", err, want)
	}

	assertPatch(t, h, "8.4", "8.4.15")
	assertPatch(t, h, "8.5", "8.5.12")

	got := updateOK(t, s, updateOptions{force: true})
	assertPatch(t, h, "8.5", "8.5.13")
	assertEditKept(t, got, ini, "; my own php.ini\n")

	if text, err := os.ReadFile(ini); err != nil || phpini.Edited(text) {
		t.Errorf("the php.ini of 8.5 after a forced update is %q, %v, want one generated from the layers", text, err)
	}
}

// assertEditKept fails unless the forced update of got kept text, the php.ini
// of 8.5 at ini, in a backup beside the new one, and nothing for 8.4.
func assertEditKept(t *testing.T, got updateResult, ini, text string) {
	t.Helper()

	backup := ini + ".phpv-bak"
	if kept := got.Versions[1].Backup; kept == nil || *kept != backup || got.Versions[0].Backup != nil {
		t.Fatalf("update --force = %+v, want the backup %s for 8.5 alone", got.Versions, backup)
	}

	if kept := readText(t, backup); kept != text {
		t.Errorf("the backup of 8.5 = %q, want %q", kept, text)
	}
}

func TestUpdate_StopsAtAPHPIniEditedByHandWhileItDownloads(t *testing.T) {
	t.Parallel()

	const edit = "; my own php.ini\n"

	h, s, _ := outdatedFolder(t, latestBuilds(t)...)
	ini := filepath.Join(h.VersionsDir(), "8.5", "php.ini")

	// The edit comes after the check that runs before every download.
	editMeanwhile := func(url, _ string) error {
		if strings.Contains(url, "8.5.13") {
			writeFile(t, ini, edit)
		}

		return nil
	}

	got := updateOK(t, s, updateOptions{steps: hearing(editMeanwhile)})

	if statuses := []string{got.Versions[0].Status, got.Versions[1].Status}; !cmp.Equal(statuses, []string{statusUpdated, statusFailed}) {
		t.Errorf("update = %q for 8.4 and 8.5, want 8.4 updated and 8.5 failed", statuses)
	}

	if edited, ok := errors.AsType[*phpini.EditedError](got.Versions[1].err); !ok || edited.Files[0].Path != ini {
		t.Errorf("the update of 8.5 failed with %v, want a *phpini.EditedError of %s", got.Versions[1].err, ini)
	}

	if text := readText(t, ini); text != edit {
		t.Errorf("the php.ini of 8.5 after the update = %q, want the edit", text)
	}

	assertPatch(t, h, "8.5", "8.5.12")
	assertNothingLeft(t, h)

	// The edit that comes during the download of a forced update is kept too.
	const late = "; a later note\n"

	editMeanwhile = func(url, _ string) error {
		if strings.Contains(url, "8.5.13") {
			writeFile(t, ini, late)
		}

		return nil
	}

	forced := updateOK(t, s, updateOptions{force: true, steps: hearing(editMeanwhile)})
	assertPatch(t, h, "8.5", "8.5.13")
	assertEditKept(t, forced, ini, late)
}

func TestUpdate_KeepsTheBackupsOfThePHPIni(t *testing.T) {
	t.Parallel()

	h, s, _ := outdatedFolder(t, latestBuilds(t)...)
	dir := filepath.Join(h.VersionsDir(), "8.5")
	want := map[string]string{"php.ini.phpv-bak": "[HOST=a.test]\n", "php.ini.phpv-bak.2": "a later one\n"}

	for name, text := range want {
		writeFile(t, filepath.Join(dir, name), text)
	}

	updateOK(t, s, updateOptions{minor: "8.5"})
	assertPatch(t, h, "8.5", "8.5.13")

	for name, text := range want {
		if got := readText(t, filepath.Join(dir, name)); got != text {
			t.Errorf("%s after the update = %q, want %q: it may be the only copy of what an import left out", name, got, text)
		}
	}
}

func TestUpdate_AcceptsThePHPIniThatInstallGenerated(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	installOK(t, installer(h, phpbuildtest.NewServer(t, fakeBuild(t, "8.5.12", "", commonDLLs()))), "8.5")

	// The first global layer turns intl on, which no fake build has.
	got := updateOK(t, installer(h, phpbuildtest.NewServer(t, latestBuilds(t)...)), updateOptions{})
	intl := []notice{{Code: noticeMissingDLL, Extension: "intl"}}
	assertResult(t, got, updateResult{Versions: []versionUpdate{{Minor: "8.5", From: "8.5.12", To: "8.5.13", Status: statusUpdated, Notices: intl}}})
	assertCurrent(t, h, "8.5")
}

func TestUpdate_RefusesWhatItCannotUpdate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		patches map[string]string
		minor   string
		match   func(err error) bool
	}{
		{name: "not_installed", patches: map[string]string{"8.4": "8.4.15"}, minor: "8.5", match: func(err error) bool {
			e, ok := errors.AsType[*notInstalledError](err)

			return ok && e.minor == "8.5"
		}},
		{name: "none_installed", match: func(err error) bool { return errors.Is(err, errNoVersions) }},
		{name: "not_a_minor_version", minor: "8.5.13", match: func(err error) bool {
			_, ok := errors.AsType[*home.VersionError](err)

			return ok
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, tc.patches)
			s := installer(h, phpbuildtest.NewServer(t, latestBuilds(t)...))

			if _, err := s.update(t.Context(), updateOptions{minor: tc.minor, steps: noDownload(t)}); !tc.match(err) {
				t.Errorf("update(%q) error = %v", tc.minor, err)
			}

			assertNothingLeft(t, h)
		})
	}
}

func TestUpdate_KeepsTheOldPatchWhenTheNewOneFails(t *testing.T) {
	t.Parallel()

	broken := fakeBuild(t, "8.5.13", "phpv_test.startup_error = broken on purpose\n", commonDLLs())

	tests := []struct {
		name  string
		build phpbuildtest.Build
		fail  phpbuildtest.Failure
		match func(err error) bool
	}{
		{name: "server_error", build: latestBuilds(t)[1], fail: phpbuildtest.ServerError, match: func(err error) bool {
			_, ok := errors.AsType[*downloadError](err)

			return ok
		}},
		{name: "php_does_not_start", build: broken, match: func(err error) bool {
			_, ok := errors.AsType[*phpini.CheckError](err)

			return ok
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s, server := outdatedFolder(t, tc.build)
			if tc.fail != 0 {
				server.Fail(tc.build.Path(), tc.fail)
			}

			if _, err := s.update(t.Context(), updateOptions{minor: "8.5", steps: quiet{}}); !tc.match(err) {
				t.Errorf("update(8.5) of a new patch that fails as %s error = %v", tc.name, err)
			}

			assertPatch(t, h, "8.5", "8.5.12")
			assertCurrent(t, h, "8.5")
			assertNothingLeft(t, h)
		})
	}
}

func TestUpdate_ChangesNothingWithoutTheIndexOrTheLock(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.12"})
	server := phpbuildtest.NewServer(t)

	unreachable := New(h, Options{ProductVersion: readPatch, Client: download.New(download.Options{Retries: -1}), Sources: phpbuild.Sources{Downloads: server.URL + "missing/"}})
	if _, err := unreachable.update(t.Context(), updateOptions{steps: noDownload(t)}); !isDownloadErrorOf(err, server.URL+"missing/") {
		t.Errorf("update without an index error = %v, want a *downloadError of the index", err)
	}

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = holder.Release() })

	if _, err := installer(h, server).update(t.Context(), updateOptions{steps: noDownload(t)}); !isLocked(err) {
		t.Errorf("update while another writer holds the lock error = %v, want a *home.LockedError", err)
	}

	assertPatch(t, h, "8.5", "8.5.12")
}

// isDownloadErrorOf reports whether err is a *downloadError of url.
func isDownloadErrorOf(err error, url string) bool {
	e, ok := errors.AsType[*downloadError](err)

	return ok && e.url == url
}

func TestUpdate_GoesOnPastAVersionThatFails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		extra string
		fail  phpbuildtest.Failure
		match func(err error) bool
	}{
		{name: "server_error", fail: phpbuildtest.ServerError, match: func(err error) bool {
			_, ok := errors.AsType[*downloadError](err)

			return ok
		}},
		{name: "php_does_not_start", extra: "phpv_test.startup_error = broken on purpose\n", match: func(err error) bool {
			_, ok := errors.AsType[*phpini.CheckError](err)

			return ok
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			u := outdatedThree(t, tc.extra)
			if tc.fail != 0 {
				u.server.Fail(u.builds[1].Path(), tc.fail)
			}

			got := updateOK(t, installer(u.home, u.server), updateOptions{})
			assertResult(t, got, updateResult{Versions: []versionUpdate{
				{Minor: "8.3", From: "8.3.20", To: "8.3.21", Status: statusUpdated},
				{Minor: "8.4", From: "8.4.15", To: "8.4.16", Status: statusFailed},
				{Minor: "8.5", From: "8.5.12", To: "8.5.13", Status: statusUpdated},
			}})

			if !tc.match(got.Versions[1].err) {
				t.Errorf("update of a new 8.4 that fails as %s: the error of 8.4 = %v", tc.name, got.Versions[1].err)
			}

			assertThreeOnDisk(t, u)
		})
	}
}

func TestUpdate_StopsAtOnceWhenTheContextEnds(t *testing.T) {
	t.Parallel()

	u := outdatedThree(t, "")
	ctx, cancel := context.WithCancel(t.Context())

	t.Cleanup(cancel)

	downloading := func(url, _ string) error {
		if url == u.url(1) {
			cancel()
		}

		return nil
	}

	got, err := installer(u.home, u.server).update(ctx, updateOptions{steps: hearing(downloading), offerRuntime: noOffer(t)})
	if !errors.Is(err, context.Canceled) || len(got.Versions) != 0 {
		t.Errorf("update with the context ended while 8.4 downloads = %+v, %v, want no result and %v", got, err, context.Canceled)
	}

	// 8.3 updated before 8.4 began to download, and 8.5 never began.
	assertPatch(t, u.home, "8.3", "8.3.21")
	assertPatch(t, u.home, "8.4", "8.4.15")
	assertPatch(t, u.home, "8.5", "8.5.12")
	assertNothingLeft(t, u.home)
}
