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
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// theUsersPhar is a composer.phar that the fake PHP cannot read, so its
// version is unknown.
const theUsersPhar = "a composer.phar of the user"

// stableReleases are the releases that the fake getcomposer.org lists as
// stable: the LTS line, 2.2.34, and the newest release, 2.11.4.
func stableReleases() []composertest.Release {
	return []composertest.Release{
		{Version: "2.2.34", Path: "/lts/composer.phar"},
		{Version: "2.11.4"},
	}
}

// versionLines are the lines of a fake composer.phar that prints what
// composer --version --no-ansi prints for Composer version.
func versionLines(version string) []string {
	return []string{"stdout Composer version " + version + " 2026-12-10 12:00:00", "stdout PHP version 8.5.13 (cli) (built: Dec 10 2026)"}
}

// linkPHP makes the fake PHP the active php.exe of h, with a php.ini beside
// it when ini is not empty. It links the fake, never copies it: a program
// that is written and run at once fails with "text file busy" on Linux.
func linkPHP(t *testing.T, h home.Home, ini string) {
	t.Helper()

	if err := os.MkdirAll(h.CurrentPath(), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.Link(phpexectest.Build(t), filepath.Join(h.CurrentPath(), "php.exe")); err != nil {
		t.Fatalf("link the fake PHP as the active php.exe: %v", err)
	}

	if ini == "" {
		return
	}

	if err := os.WriteFile(filepath.Join(h.CurrentPath(), "php.ini"), []byte(ini+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// writeScriptPhar writes lines as the composer.phar of h, for the fake PHP
// to run, and returns what it wrote.
func writeScriptPhar(t *testing.T, h home.Home, lines ...string) string {
	t.Helper()

	content := strings.Join(lines, "\n") + "\n"

	if err := os.MkdirAll(h.ComposerDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(h.ComposerPharPath(), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	return content
}

// assertOnlyThePhar fails unless composer.phar of h holds want and is the
// only file of the composer folder: a failed update leaves nothing else.
func assertOnlyThePhar(t *testing.T, h home.Home, want string) {
	t.Helper()

	if got := readPhar(t, h); got != want {
		t.Errorf("composer.phar = %q, want %q", got, want)
	}

	entries, err := os.ReadDir(h.ComposerDir())
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	if diff := cmp.Diff([]string{"composer.phar"}, names); diff != "" {
		t.Errorf("the composer folder (-want +got):\n%s", diff)
	}
}

// pathsOf returns the request paths of the files and checksums of the
// release that the server sent, as Update asks for them.
func pathsOf(release composertest.Release) []string {
	return []string{"/versions", release.URLPath() + ".sha256sum", release.URLPath()}
}

// assertDownloaded fails unless Update replaced composer.phar of h with
// the file of want, asked for the list, the checksum and the file, in that
// order, and announced the URL of the file.
func assertDownloaded(t *testing.T, h home.Home, server *composertest.Server, told *announced, want composertest.Release) {
	t.Helper()

	assertOnlyThePhar(t, h, string(want.Content()))

	if diff := cmp.Diff(pathsOf(want), server.Requests()); diff != "" {
		t.Errorf("the requests of an update to %s (-want +got):\n%s", want.Version, diff)
	}

	if diff := cmp.Diff([]string{server.URL + want.URLPath()}, told.urls); diff != "" {
		t.Errorf("the URLs announced (-want +got):\n%s", diff)
	}
}

// assertNothingDownloaded fails unless Update left composer.phar of h as
// it was, before, asked for the release list alone, and announced nothing.
func assertNothingDownloaded(t *testing.T, h home.Home, server *composertest.Server, told *announced, before string) {
	t.Helper()

	assertOnlyThePhar(t, h, before)

	if diff := cmp.Diff([]string{"/versions"}, server.Requests()); diff != "" {
		t.Errorf("the requests of an update that finds Composer up to date (-want +got):\n%s", diff)
	}

	if len(told.urls) != 0 {
		t.Errorf("Update announced %v, want nothing: it downloads nothing", told.urls)
	}
}

func TestUpdate_GetsTheNewestReleaseOfTheLineItIsOn(t *testing.T) {
	t.Parallel()

	lts := stableReleases()[0]
	newest := stableReleases()[1]

	tests := []struct {
		name      string
		installed string
		want      composertest.Release
		updated   bool
	}{
		{name: "an_older_patch_of_the_lts_line", installed: "2.2.30", want: lts, updated: true},
		{name: "a_line_that_stable_dropped", installed: "2.10.0", want: newest, updated: true},
		{name: "an_older_patch_of_the_newest_line", installed: "2.11.3", want: newest, updated: true},
		{name: "a_release_candidate_of_the_newest", installed: "2.11.4-RC1", want: newest, updated: true},
		{name: "the_newest", installed: "2.11.4", want: newest},
		{name: "the_newest_of_the_lts_line", installed: "2.2.34", want: lts},
		{name: "a_preview_newer_than_stable", installed: "2.12.0-RC1", want: newest},
		{name: "a_release_newer_than_stable", installed: "2.13.1", want: newest},
		{name: "a_patch_newer_than_the_lts", installed: "2.2.99", want: lts},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := composertest.NewServer(t, stableReleases()...)
			h := newHome(t)

			linkPHP(t, h, "")

			before := writeScriptPhar(t, h, versionLines(tc.installed)...)
			told := &announced{}

			got, err := newService(h, server.URL).Update(t.Context(), told.call)
			if err != nil {
				t.Fatalf("Update() with %s installed: %v, want none", tc.installed, err)
			}

			want := UpdateResult{From: tc.installed, To: tc.want.Version, Updated: tc.updated, Path: h.ComposerPharPath()}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("Update() with %s installed (-want +got):\n%s", tc.installed, diff)
			}

			if tc.updated {
				assertDownloaded(t, h, server, told, tc.want)

				return
			}

			assertNothingDownloaded(t, h, server, told, before)
		})
	}
}

// activate makes the active PHP of h the one that kind says: "fake" is the
// fake PHP, "broken" a php.exe that is no program, and "none" no PHP.
func activate(t *testing.T, h home.Home, kind string) {
	t.Helper()

	switch kind {
	case "fake":
		linkPHP(t, h, "")
	case "broken":
		if err := os.MkdirAll(h.CurrentPath(), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(h.CurrentPath(), "php.exe"), []byte("not a program"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUpdate_AnUnknownVersionGetsTheHighestRelease(t *testing.T) {
	t.Parallel()

	commit := "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678"

	tests := []struct {
		name  string
		php   string
		lines []string
	}{
		{name: "no_active_version", php: "none", lines: versionLines("2.2.30")},
		{name: "a_php_that_cannot_start", php: "broken", lines: versionLines("2.2.30")},
		{name: "a_composer_that_exits_with_1", php: "fake", lines: []string{"stderr PHP Fatal error: it broke", "exit 1"}},
		{name: "no_version_line", php: "fake", lines: []string{"stdout Hello", "stdout PHP version 8.5.13"}},
		{name: "a_version_line_without_a_version", php: "fake", lines: []string{"stdout Composer version"}},
		{name: "a_commit_hash", php: "fake", lines: []string{"stdout Composer version " + commit + " 2026-12-10 12:00:00"}},
		{name: "a_version_with_two_numbers", php: "fake", lines: versionLines("2.2")},
		{name: "a_version_with_four_numbers", php: "fake", lines: versionLines("2.2.30.1")},
		{name: "a_version_with_a_prefix", php: "fake", lines: versionLines("v2.2.30")},
		{name: "a_phar_the_fake_cannot_read", php: "fake", lines: []string{theUsersPhar}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := composertest.NewServer(t, stableReleases()...)
			h := newHome(t)

			activate(t, h, tc.php)

			writeScriptPhar(t, h, tc.lines...)

			got, err := newService(h, server.URL).Update(t.Context(), (&announced{}).call)
			if err != nil {
				t.Fatalf("Update() with an unknown version: %v, want none", err)
			}

			want := UpdateResult{From: "", To: "2.11.4", Updated: true, Path: h.ComposerPharPath()}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("Update() with an unknown version (-want +got):\n%s", diff)
			}

			assertOnlyThePhar(t, h, string(stableReleases()[1].Content()))
		})
	}
}

func TestUpdate_ReadsTheVersionWithThePhpIniBesideTheActivePHP(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)
	h := newHome(t)

	// The version is the value of a setting, which only the php.ini gives.
	linkPHP(t, h, `date.timezone = "Composer version 2.2.30 2026-12-10 12:00:00"`)
	writeScriptPhar(t, h, "setting date.timezone")

	got, err := newService(h, server.URL).Update(t.Context(), (&announced{}).call)
	if err != nil {
		t.Fatalf("Update() error = %v, want none", err)
	}

	want := UpdateResult{From: "2.2.30", To: "2.2.34", Updated: true, Path: h.ComposerPharPath()}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Update() (-want +got):\n%s", diff)
	}
}

func TestUpdate_AnUnknownVersionWhoseFileIsTheTargetIsUpToDate(t *testing.T) {
	t.Parallel()

	newest := stableReleases()[1]
	server := composertest.NewServer(t, stableReleases()...)
	h := newHome(t)

	linkPHP(t, h, "")

	// The file of the release is no script, so the fake PHP cannot read its
	// version: only its SHA-256 shows what it is.
	if err := os.MkdirAll(h.ComposerDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(h.ComposerPharPath(), newest.Content(), 0o600); err != nil {
		t.Fatal(err)
	}

	told := &announced{}

	got, err := newService(h, server.URL).Update(t.Context(), told.call)
	if err != nil {
		t.Fatalf("Update() error = %v, want none", err)
	}

	want := UpdateResult{From: "2.11.4", To: "2.11.4", Updated: false, Path: h.ComposerPharPath()}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Update() (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]string{"/versions", newest.URLPath() + ".sha256sum"}, server.Requests()); diff != "" {
		t.Errorf("the requests of an update that matches the checksum (-want +got):\n%s", diff)
	}

	if len(told.urls) != 0 {
		t.Errorf("Update announced %v, want nothing: it downloads nothing", told.urls)
	}

	assertOnlyThePhar(t, h, string(newest.Content()))
}

func TestUpdate_StopsWithoutComposerPhar(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)
	h := newHome(t)

	linkPHP(t, h, "")

	_, err := newService(h, server.URL).Update(t.Context(), (&announced{}).call)
	if !errors.Is(err, ErrNotInstalled) {
		t.Errorf("Update() error = %v, want ErrNotInstalled", err)
	}

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("the server got %v, want no request: there is nothing to update", requests)
	}

	if _, err := os.Lstat(h.ComposerDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the composer folder after an update with no composer.phar: %v, want it still missing", err)
	}
}

func TestUpdate_ALeftoverOfAnEarlierRunIsRemoved(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)
	h := newHome(t)

	linkPHP(t, h, "")
	writeScriptPhar(t, h, versionLines("2.11.4")...)

	leftover := filepath.Join(h.ComposerDir(), ".tmp-composer.phar-1234")
	if err := os.WriteFile(leftover, []byte("half a download"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := newService(h, server.URL).Update(t.Context(), (&announced{}).call); err != nil {
		t.Fatalf("Update() error = %v, want none", err)
	}

	if _, err := os.Lstat(leftover); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the leftover of an earlier run after Update: %v, want it removed", err)
	}
}

func TestUpdate_AFailedDownloadLeavesComposerPharAsItWas(t *testing.T) {
	t.Parallel()

	newest := stableReleases()[1]

	tests := []struct {
		name   string
		tamper func(server *composertest.Server)
		check  func(t *testing.T, err error, url string)

		// path is what the error names: the file that failed, and the
		// checksum, or the list, that is no sum, or breaks the rules.
		path string
	}{
		{
			name:   "the_file_fails",
			tamper: func(s *composertest.Server) { s.Fail(newest.URLPath(), composertest.ServerError) },
			check:  assertDownloadError, path: newest.URLPath(),
		},
		{
			name:   "the_file_has_other_bytes",
			tamper: func(s *composertest.Server) { s.Fail(newest.URLPath(), composertest.WrongChecksum) },
			check:  assertChecksumError, path: newest.URLPath(),
		},
		{
			name:   "the_checksum_fails",
			tamper: func(s *composertest.Server) { s.Fail(newest.URLPath()+".sha256sum", composertest.ServerError) },
			check:  assertDownloadError, path: newest.URLPath() + ".sha256sum",
		},
		{
			name:   "the_checksum_is_no_sum",
			tamper: func(s *composertest.Server) { s.Serve(newest.URLPath()+".sha256sum", "not a sum  composer.phar\n") },
			check:  assertReleasesError, path: newest.URLPath() + ".sha256sum",
		},
		{
			name:   "the_list_breaks_the_rules",
			tamper: func(s *composertest.Server) { s.Serve("/versions", `{"stable":[]}`) },
			check:  assertReleasesError, path: "/versions",
		},
		{
			name:   "the_list_fails",
			tamper: func(s *composertest.Server) { s.Fail("/versions", composertest.ServerError) },
			check:  assertDownloadError, path: "/versions",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := composertest.NewServer(t, stableReleases()...)
			tc.tamper(server)

			h := newHome(t)

			linkPHP(t, h, "")

			before := writeScriptPhar(t, h, versionLines("2.10.0")...)

			_, err := newService(h, server.URL).Update(t.Context(), (&announced{}).call)
			tc.check(t, err, server.URL+tc.path)
			assertOnlyThePhar(t, h, before)
		})
	}
}

// assertDownloadError fails unless err is a *downloadError of url.
func assertDownloadError(t *testing.T, err error, url string) {
	t.Helper()

	if failed, ok := errors.AsType[*downloadError](err); !ok || failed.url != url {
		t.Errorf("Update() error = %v, want a *downloadError of %s", err, url)
	}
}

// assertChecksumError fails unless err is a *download.ChecksumError of url.
func assertChecksumError(t *testing.T, err error, url string) {
	t.Helper()

	if mismatch, ok := errors.AsType[*download.ChecksumError](err); !ok || mismatch.URL != url {
		t.Errorf("Update() error = %v, want a *download.ChecksumError of %s", err, url)
	}
}

// assertReleasesError fails unless err is a *releasesError of url.
func assertReleasesError(t *testing.T, err error, url string) {
	t.Helper()

	if broken, ok := errors.AsType[*releasesError](err); !ok || broken.url != url {
		t.Errorf("Update() error = %v, want a *releasesError of %s", err, url)
	}
}

func TestUpdate_StopsWhenTheAnnouncementFails(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)
	h := newHome(t)
	cause := errors.New("stderr is closed")

	linkPHP(t, h, "")

	before := writeScriptPhar(t, h, versionLines("2.10.0")...)

	_, err := newService(h, server.URL).Update(t.Context(), (&announced{err: cause}).call)
	if !errors.Is(err, cause) {
		t.Errorf("Update() error = %v, want the error of the announcement", err)
	}

	assertOnlyThePhar(t, h, before)
}

func TestUpdate_ReportsTheLockAnotherPhpvHolds(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)
	h := newHome(t)

	linkPHP(t, h, "")

	before := writeScriptPhar(t, h, versionLines("2.10.0")...)

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := holder.Release(); err != nil {
			t.Error(err)
		}
	})

	_, err = newService(h, server.URL).Update(t.Context(), (&announced{}).call)
	if locked, ok := errors.AsType[*home.LockedError](err); !ok || locked.Path != h.LockPath() {
		t.Errorf("Update() error = %v, want a *home.LockedError of %s", err, h.LockPath())
	}

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("the server got %v, want no request while the lock is taken", requests)
	}

	assertOnlyThePhar(t, h, before)
}

func TestUpdate_ReleasesTheLockWhenItEnds(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)
	h := newHome(t)

	linkPHP(t, h, "")
	writeScriptPhar(t, h, versionLines("2.10.0")...)

	service := newService(h, server.URL)

	for range 2 {
		if _, err := service.Update(t.Context(), (&announced{}).call); err != nil {
			t.Fatalf("Update() error = %v, want none: the run before released the lock", err)
		}
	}
}
