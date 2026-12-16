package selfupdate

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/selfupdate/selfupdatetest"
)

const oldPhpv = "the old phpv"

// update is one machine for phpv self-update: a phpv.exe that runs, a phpv
// folder, a fake release page, and the options that tie them.
type update struct {
	exe     string
	home    home.Home
	server  *selfupdatetest.Server
	release selfupdatetest.Release
	opts    Options
}

// otherArch returns an architecture that is not the one of this machine.
func otherArch() string {
	if runtime.GOARCH == "arm64" {
		return "amd64"
	}

	return "arm64"
}

// newUpdate returns a machine whose phpv.exe is the version current and
// whose latest release, with a zip for every architecture, is latest.
func newUpdate(t *testing.T, current, latest string) update {
	t.Helper()

	zip := selfupdatetest.PhpvZip(t, newPhpv(t))
	release := selfupdatetest.Release{Version: latest, Zips: map[string][]byte{runtime.GOARCH: zip, otherArch(): zip}}

	return withRelease(t, current, release)
}

// withRelease returns a machine whose latest release is release.
func withRelease(t *testing.T, current string, release selfupdatetest.Release) update {
	t.Helper()

	exe := writeFile(t, filepath.Join(t.TempDir(), "phpv.exe"), oldPhpv)
	server := selfupdatetest.NewServer(t, release)
	h := home.New(filepath.Join(t.TempDir(), "phpv ñandú"), home.Options{BusyWait: testBusyWait})

	return update{
		exe: exe, home: h, server: server, release: release,
		opts: Options{
			Executable: exe, Version: current, ReleasesURL: server.URL,
			Composer:     composer.New(h, testClient(), ""),
			UninstallKey: noUninstallEntries,
			Now:          steppingClock(),
		},
	}
}

// noUninstallEntries is a registry key that no test creates, so the
// machine of a test lists no program that WinGet installed.
const noUninstallEntries = `Software\phpv-test-no-uninstall-entries`

// testBusyWait is how long a test gives a file that another handle holds:
// milliseconds, where production waits 2 seconds.
const testBusyWait = 50 * time.Millisecond

// testClient returns the client of a test, with the backoff of its retries
// and the wait for a busy file in milliseconds.
func testClient() *download.Client {
	return download.New(download.Options{Backoff: time.Millisecond, BusyWait: testBusyWait})
}

// withLauncher writes the launcher of Composer that the phpv of version
// copied, and returns the machine.
func (u update) withLauncher(t *testing.T, version string) update {
	t.Helper()

	if err := os.MkdirAll(u.home.BinDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	writeFile(t, u.home.LauncherPath(), "the old launcher")
	writeFile(t, u.home.LauncherVersionPath(), version)

	return u
}

// run runs the update of the machine.
func (u update) run(t *testing.T) (Result, error) {
	t.Helper()

	return New(testClient(), u.opts).Run(t.Context())
}

// zipRequests returns the requests of the server that asked for a zip.
func (u update) zipRequests() []string {
	var zips []string

	for _, path := range u.server.Requests() {
		for arch := range u.release.Zips {
			if path == u.release.ZipPath(arch) {
				zips = append(zips, path)
			}
		}
	}

	return zips
}

// checksumRequests are the requests of a run that read the latest
// release: its checksums, through the redirect to the tag.
func (u update) checksumRequests() []string {
	return []string{selfupdatetest.LatestChecksumsPath, u.release.ChecksumsPath()}
}

// assertUntouched fails unless the folder of the phpv.exe holds only it,
// with its old bytes, and the launcher is as withLauncher wrote it.
func (u update) assertUntouched(t *testing.T) {
	t.Helper()

	assertEntries(t, filepath.Dir(u.exe), "phpv.exe")
	assertContent(t, u.exe, oldPhpv)
}

func ptr(s string) *string {
	return &s
}

func TestRun_AScoopInstallGetsNoUpdateAndMakesNoRequest(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.1.0", "v0.1.1")
	scoop := t.TempDir()
	makeDirs(t, scoop, "shims", "apps/phpv/current")
	u.opts.Executable = writeFile(t, filepath.Join(scoop, "apps", "phpv", "current", "phpv.exe"), oldPhpv)

	got, err := u.run(t)

	want := Result{Scoop: true, Current: "v0.1.0"}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(Result{}), ignoreDownload()); err != nil || diff != "" {
		t.Errorf("Run() of a Scoop install = %+v, %v, want %+v (-want +got):\n%s", got, err, want, diff)
	}

	if requests := u.server.Requests(); len(requests) != 0 {
		t.Errorf("a Scoop run asked the server for %v, want no request", requests)
	}

	assertEntries(t, filepath.Dir(u.opts.Executable), "phpv.exe")
}

func TestRun_AServiceWithoutWhatTheProgramGivesIsIncomplete(t *testing.T) {
	t.Parallel()

	tests := map[string]func(opts *Options){
		"no_executable":    func(opts *Options) { opts.Executable = "" },
		"no_releases_url":  func(opts *Options) { opts.ReleasesURL = "" },
		"no_uninstall_key": func(opts *Options) { opts.UninstallKey = "" },
	}

	for name, unset := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			u := newUpdate(t, "v0.1.0", "v0.1.1")
			unset(&u.opts)

			if got, err := u.run(t); !errors.Is(err, errIncomplete) {
				t.Errorf("Run() with %s = %+v, %v, want errIncomplete", name, got, err)
			}

			if requests := u.server.Requests(); len(requests) != 0 {
				t.Errorf("an incomplete run asked the server for %v, want no request", requests)
			}

			u.assertUntouched(t)
		})
	}
}

func TestRun_AVersionThatIsNoReleaseStopsBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	versions := []string{"(devel)", "v0.1.1-0.20261211093000-3f2a9c1d4e5b", "v0.0.0-20261211093000-3f2a9c1d4e5b", "v0.1.0+dirty", "0.1.0", ""}

	for _, version := range versions {
		t.Run(nameOf("version_"+version), func(t *testing.T) {
			t.Parallel()

			u := newUpdate(t, version, "v0.1.1")

			got, err := u.run(t)

			notRelease, ok := asNotARelease(err)
			if !ok || notRelease.version != version {
				t.Errorf("Run() of phpv %q = %+v, %v, want a *notAReleaseError for it", version, got, err)
			}

			if requests := u.server.Requests(); len(requests) != 0 {
				t.Errorf("a phpv that is no release asked the server for %v, want no request", requests)
			}

			u.assertUntouched(t)
		})
	}
}

func TestRun_TheNewestReleaseWritesNothing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		current, latest string
	}{
		{name: "the_same_version", current: "v0.1.1", latest: "v0.1.1"},
		{name: "an_older_latest_release", current: "v0.2.0", latest: "v0.1.9"},
		{name: "an_older_latest_by_numbers_not_by_text", current: "v0.10.0", latest: "v0.9.0"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			u := newUpdate(t, tc.current, tc.latest).withLauncher(t, tc.current)

			got, err := u.run(t)

			want := Result{Current: tc.current, Latest: ptr(tc.latest)}
			if diff := cmp.Diff(want, got, cmp.AllowUnexported(Result{}), ignoreDownload()); err != nil || diff != "" {
				t.Errorf("Run() with phpv %s and the latest %s = %+v, %v, want %+v (-want +got):\n%s", tc.current, tc.latest, got, err, want, diff)
			}

			if diff := cmp.Diff(u.checksumRequests(), u.server.Requests()); diff != "" {
				t.Errorf("requests of the run (-want +got):\n%s", diff)
			}

			u.assertUntouched(t)
			assertContent(t, u.home.LauncherPath(), "the old launcher")
			assertContent(t, u.home.LauncherVersionPath(), tc.current)
		})
	}
}

func TestRun_AnUpdatePutsTheNewPhpvInPlaceAndKeepsTheOldOneAsOld(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		current, latest string
	}{
		{name: "a_patch", current: "v0.1.0", latest: "v0.1.1"},
		{name: "by_numbers_not_by_text", current: "v0.9.0", latest: "v0.10.0"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			u := newUpdate(t, tc.current, tc.latest).withLauncher(t, tc.current)

			got, err := u.run(t)

			want := Result{Current: tc.current, Latest: ptr(tc.latest), Updated: true, LauncherCopied: true}
			if diff := cmp.Diff(want, got, cmp.AllowUnexported(Result{}), ignoreDownload()); err != nil || diff != "" {
				t.Fatalf("Run() = %+v, %v, want %+v (-want +got):\n%s", got, err, want, diff)
			}

			assertContent(t, u.exe, newPhpv(t))
			assertContent(t, oldPath(u.exe), oldPhpv)
			assertEntries(t, filepath.Dir(u.exe), "phpv.exe", "phpv.exe.old")
			assertContent(t, u.home.LauncherPath(), newPhpv(t))
			assertContent(t, u.home.LauncherVersionPath(), tc.latest)

			wantRequests := append(u.checksumRequests(), u.release.ZipPath(runtime.GOARCH))
			if diff := cmp.Diff(wantRequests, u.server.Requests()); diff != "" {
				t.Errorf("requests of the run (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRun_AnUpdateKeepsThePermissionsOfThePhpvThatWasThere(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("Windows has no permission bits to keep")
	}

	u := newUpdate(t, "v0.1.0", "v0.1.1")
	if err := os.Chmod(u.exe, 0o751); err != nil {
		t.Fatal(err)
	}

	if _, err := u.run(t); err != nil {
		t.Fatalf("Run() = %v, want nil", err)
	}

	if info, err := os.Stat(u.exe); err != nil || info.Mode().Perm() != 0o751 {
		t.Errorf("the new phpv has mode %v, %v, want 0751", info, err)
	}
}

func TestRun_WithoutALauncherTheUpdateCopiesNone(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.1.0", "v0.1.1")

	got, err := u.run(t)

	want := Result{Current: "v0.1.0", Latest: ptr("v0.1.1"), Updated: true}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(Result{}), ignoreDownload()); err != nil || diff != "" {
		t.Errorf("Run() without a launcher = %+v, %v, want %+v (-want +got):\n%s", got, err, want, diff)
	}

	assertContent(t, u.exe, newPhpv(t))

	if _, err := os.Stat(u.home.BinDir()); !os.IsNotExist(err) {
		t.Errorf("stat of bin after an update without a launcher = %v, want no folder", err)
	}
}

func TestRun_WithoutAPhpvFolderTheUpdateRefreshesNoLauncher(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.1.0", "v0.1.1")
	u.opts.Composer = nil

	got, err := u.run(t)

	want := Result{Current: "v0.1.0", Latest: ptr("v0.1.1"), Updated: true}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(Result{}), ignoreDownload()); err != nil || diff != "" {
		t.Errorf("Run() without a phpv folder = %+v, %v, want %+v (-want +got):\n%s", got, err, want, diff)
	}

	assertContent(t, u.exe, newPhpv(t))
}

func TestRun_AnOldPhpvThatCanBeDeletedIsDeletedFirst(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.1.0", "v0.1.1")
	writeFile(t, oldPath(u.exe), "a phpv from an earlier update")

	if _, err := u.run(t); err != nil {
		t.Fatalf("Run() = %v, want nil", err)
	}

	assertContent(t, u.exe, newPhpv(t))
	assertContent(t, oldPath(u.exe), oldPhpv)
	assertEntries(t, filepath.Dir(u.exe), "phpv.exe", "phpv.exe.old")
}

func TestRun_ADownloadThatFailsLeavesTheFolderAsItWas(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		spoil func(u update)
		check func(t *testing.T, err error)
	}{
		{
			name:  "a_checksum_that_does_not_match",
			spoil: func(u update) { u.server.Fail(u.release.ZipPath(runtime.GOARCH), selfupdatetest.WrongChecksum) },
			check: func(t *testing.T, err error) { t.Helper(); assertChecksumError(t, err) },
		},
		{
			name:  "a_zip_that_fails",
			spoil: func(u update) { u.server.Fail(u.release.ZipPath(runtime.GOARCH), selfupdatetest.ServerError) },
			check: func(t *testing.T, err error) { t.Helper(); assertDownloadError(t, err) },
		},
		{
			name:  "checksums_that_fail",
			spoil: func(u update) { u.server.Fail(selfupdatetest.LatestChecksumsPath, selfupdatetest.ServerError) },
			check: func(t *testing.T, err error) { t.Helper(); assertDownloadError(t, err) },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			u := newUpdate(t, "v0.1.0", "v0.1.1").withLauncher(t, "v0.1.0")
			tc.spoil(u)

			got, err := u.run(t)
			if got.Updated {
				t.Errorf("Run() = %+v, want no update", got)
			}

			tc.check(t, err)
			u.assertUntouched(t)
			assertContent(t, u.home.LauncherPath(), "the old launcher")
			assertContent(t, u.home.LauncherVersionPath(), "v0.1.0")
		})
	}
}

func TestRun_AReleaseThatHoldsNoPhpvExeLeavesTheFolderAsItWas(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		zip  []byte
	}{
		{name: "a_zip_without_it", zip: selfupdatetest.Zip(t, map[string]string{"LICENSE": "license", "NOTICE": "notice"})},
		{name: "a_file_that_is_no_zip", zip: []byte("not a zip")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			release := selfupdatetest.Release{Version: "v0.1.1", Zips: map[string][]byte{runtime.GOARCH: tc.zip}}
			u := withRelease(t, "v0.1.0", release).withLauncher(t, "v0.1.0")

			_, err := u.run(t)

			if build, ok := asNoReleaseBuild(err); !ok || build.arch != runtime.GOARCH {
				t.Errorf("Run() = %v, want a *noReleaseBuildError for %s", err, runtime.GOARCH)
			}

			u.assertUntouched(t)
			assertContent(t, u.home.LauncherPath(), "the old launcher")
		})
	}
}

func TestRun_AReleaseWithoutTheZipOfThisArchitectureStopsBeforeAnyZip(t *testing.T) {
	t.Parallel()

	release := selfupdatetest.Release{Version: "v0.1.1", Zips: map[string][]byte{otherArch(): selfupdatetest.PhpvZip(t, newPhpv(t))}}
	u := withRelease(t, "v0.1.0", release)

	_, err := u.run(t)

	if build, ok := asNoReleaseBuild(err); !ok || build.arch != runtime.GOARCH {
		t.Errorf("Run() = %v, want a *noReleaseBuildError for %s", err, runtime.GOARCH)
	}

	if zips := u.zipRequests(); len(zips) != 0 {
		t.Errorf("a release without the zip of this machine made the run ask for %v, want no zip", zips)
	}

	u.assertUntouched(t)
}

func TestRun_NeedsTheExecutableAndTheReleasesURL(t *testing.T) {
	t.Parallel()

	for name, clear := range map[string]func(o *Options){
		"no_executable": func(o *Options) { o.Executable = "" },
		"no_url":        func(o *Options) { o.ReleasesURL = "" },
	} {
		u := newUpdate(t, "v0.1.0", "v0.1.1")
		clear(&u.opts)

		if _, err := u.run(t); err == nil {
			t.Errorf("Run() with %s = nil, want an error", name)
		}

		if requests := u.server.Requests(); len(requests) != 0 {
			t.Errorf("Run() with %s asked the server for %v, want no request", name, requests)
		}
	}
}

func TestRun_ReadsTheReleasesURLWithAFinalSlash(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.1.0", "v0.1.1")
	u.opts.ReleasesURL += "/"

	if got, err := u.run(t); err != nil || !got.Updated {
		t.Errorf("Run() with a final slash in the URL = %+v, %v, want an update", got, err)
	}
}

func TestClean(t *testing.T) {
	t.Parallel()

	t.Run("deletes_the_old_phpv_and_nothing_else", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		exe := writeFile(t, filepath.Join(dir, "phpv.exe"), newPhpv(t))
		writeFile(t, oldPath(exe), oldPhpv)
		writeFile(t, filepath.Join(dir, "phpv.exe.keep"), "another file")

		if err := Clean(exe); err != nil {
			t.Fatalf("Clean(%s) = %v, want nil", exe, err)
		}

		assertEntries(t, dir, "phpv.exe", "phpv.exe.keep")
		assertContent(t, exe, newPhpv(t))
	})

	t.Run("does_nothing_without_an_old_phpv", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		exe := writeFile(t, filepath.Join(dir, "phpv.exe"), newPhpv(t))

		if err := Clean(exe); err != nil {
			t.Errorf("Clean(%s) without an old phpv = %v, want nil", exe, err)
		}

		assertEntries(t, dir, "phpv.exe")
	})

	t.Run("does_nothing_without_an_executable", func(t *testing.T) {
		t.Parallel()

		if err := Clean(""); err != nil {
			t.Errorf("Clean(%q) = %v, want nil", "", err)
		}
	})

	t.Run("reports_a_file_it_cannot_delete", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		exe := filepath.Join(dir, "phpv.exe")

		// A folder that holds a file cannot be removed like a file, on any
		// system, and stands for the old phpv that cannot be deleted.
		makeDirs(t, dir, "phpv.exe.old")
		writeFile(t, filepath.Join(dir, "phpv.exe.old", "inside"), "a file")

		if err := Clean(exe); err == nil {
			t.Error("Clean of an old phpv that cannot be deleted = nil, want an error")
		}

		assertEntries(t, dir, "phpv.exe.old")
	})
}
