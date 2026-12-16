package versions

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// baseIni stands in for the php.ini-development of a build.
const baseIni = "[PHP]\nengine = On\nmemory_limit = 128M\n"

// fakeBuild returns a fake build of PHP patch, like 8.5.13: the fake PHP
// as php.exe, a php.ini-development that ends with extra, the product
// version file that readPatch reads, and in ext the DLL of each extension
// of dlls.
func fakeBuild(t *testing.T, patch, extra string, dlls map[string]platformtest.PE) phpbuildtest.Build {
	t.Helper()

	program, err := os.ReadFile(phpexectest.Build(t))
	if err != nil {
		t.Fatalf("read the fake PHP: %v", err)
	}

	files := map[string][]byte{
		"php.exe":             program,
		"php.ini-development": []byte(baseIni + extra),
		productVersionFile:    []byte(patch),
	}

	for name, dll := range dlls {
		file := "php_" + name + ".dll"
		files["ext/"+file] = dll.Bytes(file)
	}

	return phpbuildtest.Build{Version: patch, Compiler: "vs17", Files: files}
}

// commonDLLs returns the DLLs of a fake build: every extension that the
// first global layer turns on but intl, and a Zend opcache that no layer
// turns on.
func commonDLLs() map[string]platformtest.PE {
	module := platformtest.PE{Exports: []string{"get_module"}}
	dlls := map[string]platformtest.PE{"opcache": {Exports: []string{"zend_extension_entry"}}}

	for _, name := range []string{"curl", "fileinfo", "mbstring", "openssl", "sodium", "zip"} {
		dlls[name] = module
	}

	return dlls
}

// installer returns a Service of h that downloads from server, with
// retries that wait a millisecond, on a machine whose VC++ runtime serves
// every PHP.
func installer(h home.Home, server *phpbuildtest.Server) *Service {
	return New(h, installOptions(server))
}

// installOptions returns the options of a Service that installs from
// server, with retries that wait a millisecond, on a machine whose VC++
// runtime serves every PHP.
func installOptions(server *phpbuildtest.Server) Options {
	return Options{
		ProductVersion: readPatch,
		CheckVCRuntime: enoughRuntime,
		Client:         download.New(download.Options{Backoff: time.Millisecond}),
		Sources:        phpbuild.Sources{Downloads: server.URL},
	}
}

// noDownload is the downloading of an install that must download nothing.
func noDownload(t *testing.T) func(string, string) error {
	t.Helper()

	return func(url, _ string) error {
		t.Errorf("install downloads %s, want no download", url)

		return nil
	}
}

// installOK installs minor with s, records the URLs it downloads, and
// stops the test when it fails.
func installOK(t *testing.T, s *Service, minor string) (installResult, []string) {
	t.Helper()

	var urls []string

	result, err := s.install(t.Context(), minor, func(url, _ string) error {
		urls = append(urls, url)

		return nil
	}, noOffer(t))
	if err != nil {
		t.Fatalf("install(%s) error = %v", minor, err)
	}

	return result, urls
}

// readText returns the content of the file at path, and "" when it is
// missing.
func readText(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}

	return string(data)
}

// assertNothingLeft fails when versions holds a staging folder, a zip or
// any other temporary file: what a failed or finished run must not leave.
func assertNothingLeft(t *testing.T, h home.Home) {
	t.Helper()

	entries, err := os.ReadDir(h.VersionsDir())
	if errors.Is(err, fs.ErrNotExist) {
		return
	}

	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			t.Errorf("%s holds %s, want nothing that a run leaves", h.VersionsDir(), entry.Name())
		}
	}
}

// assertNotInstalled fails when minor has a folder or is the active
// version, or when the run left anything.
func assertNotInstalled(t *testing.T, h home.Home, minor string) {
	t.Helper()

	if _, err := os.Lstat(filepath.Join(h.VersionsDir(), minor)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of %s exists after a failed install: %v", minor, err)
	}

	if _, err := os.Lstat(h.CurrentPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("current exists after a failed install: %v", err)
	}

	assertNothingLeft(t, h)
}

func TestInstall_FirstVersionGetsTheGlobalLayerItsPHPIniAndCurrent(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	build := fakeBuild(t, "8.5.13", "", commonDLLs())
	server := phpbuildtest.NewServer(t, build)

	got, urls := installOK(t, installer(h, server), "8.5")

	dir := filepath.Join(h.VersionsDir(), "8.5")
	want := installResult{
		Minor: "8.5", Patch: "8.5.13", Path: dir, Active: true, Source: server.URL + build.Path(),
		Notices: []notice{{Code: noticeMissingDLL, Extension: "intl"}}, activated: true,

		// The runtime was checked on the staged php.exe, before its folder
		// got the name of the version.
		VCRuntime: vcRuntimeResult{
			Needed: "14.40", Installed: "14.44", Enough: true, minor: "8.5",
			needed: platform.LinkerVersion{Major: 14, Minor: 40},
			phpExe: filepath.Join(h.VersionsDir(), ".tmp-8.5", "php.exe"), link: VCRedistURL,
		},
	}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(installResult{}, vcRuntimeResult{})); diff != "" {
		t.Errorf("install(8.5) (-want +got):\n%s", diff)
	}

	if want := []string{server.URL + build.Path()}; !cmp.Equal(urls, want) {
		t.Errorf("install(8.5) downloads %q, want %q", urls, want)
	}

	if layer := readText(t, h.GlobalLayerPath()); !strings.Contains(layer, "intl = true") {
		t.Errorf("the global layer after a first install is %q, want the first global layer", layer)
	}

	ini := readText(t, filepath.Join(dir, "php.ini"))
	for _, line := range []string{"extension=php_curl.dll", "extension=php_zip.dll", `extension_dir = "ext"`} {
		if !strings.Contains(ini, line+"\n") {
			t.Errorf("the php.ini of 8.5 lacks %q:\n%s", line, ini)
		}
	}

	for _, extension := range []string{"intl", "opcache"} {
		if strings.Contains(ini, "extension=php_"+extension+".dll") {
			t.Errorf("the php.ini of 8.5 loads %s:\n%s", extension, ini)
		}
	}

	assertCurrent(t, h, "8.5")
	assertNothingLeft(t, h)
}

func TestInstall_ASecondVersionKeepsTheActiveOneAndTheGlobalLayerAsTheUserLeftThem(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	server := phpbuildtest.NewServer(t, fakeBuild(t, "8.4.16", "", commonDLLs()), fakeBuild(t, "8.5.13", "", commonDLLs()))
	s := installer(h, server)

	installOK(t, s, "8.4")

	if err := os.Remove(h.GlobalLayerPath()); err != nil {
		t.Fatal(err)
	}

	got, _ := installOK(t, s, "8.5")
	if got.Active || got.activated || len(got.Notices) != 0 {
		t.Errorf("install(8.5) after 8.4 = %+v, want 8.5 inactive and no notice without a global layer", got)
	}

	assertCurrent(t, h, "8.4")

	if _, err := os.Lstat(h.GlobalLayerPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("install(8.5) wrote a global layer again after the user removed it: %v", err)
	}
}

func TestInstall_AnInstalledVersionReportsItsPatchAndBecomesActiveWhenNoneIs(t *testing.T) {
	t.Parallel()

	// The index cannot be read: an installed version needs no download.
	server := phpbuildtest.NewServer(t)

	type activation struct {
		name    string
		current func(t *testing.T, h home.Home)
		want    installResult
	}

	tests := []activation{
		{name: "none_active", current: func(*testing.T, home.Home) {},
			want: installResult{Active: true, activated: true}},
		{name: "already_active", current: func(t *testing.T, h home.Home) { t.Helper(); activate(t, h, "8.5") },
			want: installResult{Active: true}},
		{name: "another_active", current: func(t *testing.T, h home.Home) { t.Helper(); activate(t, h, "8.4") },
			want: installResult{}},
	}

	tests = append(tests, activation{name: "current_empty_folder", want: installResult{Active: true, activated: true},
		current: func(t *testing.T, h home.Home) {
			t.Helper()

			if err := os.Mkdir(h.CurrentPath(), 0o750); err != nil {
				t.Fatal(err)
			}
		}})

	// A current that points at no version leaves no version active, so
	// install switches it, but a real folder stays as it is, as phpv use
	// leaves it, and install names it.
	for _, broken := range brokenCurrents() {
		want := installResult{Active: true, activated: true}
		if broken.name == "real_folder" {
			want = installResult{realCurrent: "current"}
		}

		tests = append(tests, activation{name: "current_" + broken.name, current: broken.apply, want: want})
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, map[string]string{"8.3": "8.3.29", "8.4": "8.4.16", "8.5": "8.5.1"})
			tc.current(t, h)

			s := New(h, Options{ProductVersion: readPatch, Client: download.New(download.Options{}), Sources: phpbuild.Sources{Downloads: server.URL + "missing/"}})

			got, err := s.install(t.Context(), "8.5", noDownload(t), noOffer(t))
			if err != nil {
				t.Fatalf("install(8.5) of an installed version error = %v", err)
			}

			want := tc.want
			if want.realCurrent != "" {
				want.realCurrent = h.CurrentPath()
			}

			want.Minor, want.Patch, want.Path, want.AlreadyInstalled = "8.5", "8.5.1", filepath.Join(h.VersionsDir(), "8.5"), true
			want.Notices = []notice{}

			if diff := cmp.Diff(want, got, cmp.AllowUnexported(installResult{}, vcRuntimeResult{})); diff != "" {
				t.Errorf("install(8.5) of an installed version (-want +got):\n%s", diff)
			}
		})
	}
}

// downloadFailure is a way the download of a build fails, with the error
// install must return for it.
type downloadFailure struct {
	name    string
	failure phpbuildtest.Failure
	match   func(err error, url string) bool
}

func downloadFailures() []downloadFailure {
	isDownloadError := func(err error, url string) bool {
		e, ok := errors.AsType[*downloadError](err)

		return ok && e.url == url
	}

	return []downloadFailure{
		{name: "wrong_checksum", failure: phpbuildtest.WrongChecksum, match: func(err error, url string) bool {
			e, ok := errors.AsType[*download.ChecksumError](err)

			return ok && e.URL == url
		}},
		{name: "cut_download", failure: phpbuildtest.CutBody, match: isDownloadError},
		{name: "server_error", failure: phpbuildtest.ServerError, match: isDownloadError},
	}
}

func TestInstall_LeavesNothingWhenTheDownloadFails(t *testing.T) {
	t.Parallel()

	build := fakeBuild(t, "8.5.13", "", commonDLLs())

	for _, tc := range downloadFailures() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, nil)
			server := phpbuildtest.NewServer(t, build)
			server.Fail(build.Path(), tc.failure)

			_, err := installer(h, server).install(t.Context(), "8.5", func(string, string) error { return nil }, noOffer(t))
			if !tc.match(err, server.URL+build.Path()) {
				t.Errorf("install(8.5) of a download that fails as %s error = %v", tc.name, err)
			}

			assertNotInstalled(t, h, "8.5")
		})
	}
}

func TestInstall_LeavesNothingWhenTheBuildFailsItsChecks(t *testing.T) {
	t.Parallel()

	unsafeBuild := fakeBuild(t, "8.5.13", "", commonDLLs())
	unsafeBuild.Files["../escape.txt"] = []byte("out of the staging folder")

	tests := []struct {
		name  string
		build phpbuildtest.Build
		layer string
		match func(err error) bool
	}{
		{
			name:  "php_does_not_start",
			build: fakeBuild(t, "8.5.13", "phpv_test.startup_error = broken on purpose\n", commonDLLs()),
			match: func(err error) bool { _, ok := errors.AsType[*phpini.CheckError](err); return ok },
		},
		{
			name:  "its_layer_turns_on_a_missing_dll",
			build: fakeBuild(t, "8.5.13", "", commonDLLs()),
			layer: "[extensions]\nxdebug = true\n",
			match: func(err error) bool { _, ok := errors.AsType[*phpini.MissingDLLError](err); return ok },
		},
		{
			name:  "zip_entry_leaves_the_staging_folder",
			build: unsafeBuild,
			match: func(err error) bool { _, ok := errors.AsType[*unsafeEntryError](err); return ok },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, nil)
			if tc.layer != "" {
				writeLayer(t, h, "8.5", tc.layer)
			}

			_, err := installer(h, phpbuildtest.NewServer(t, tc.build)).install(t.Context(), "8.5", func(string, string) error { return nil }, noOffer(t))
			if !tc.match(err) {
				t.Errorf("install(8.5) of a build that fails as %s error = %v", tc.name, err)
			}

			assertNotInstalled(t, h, "8.5")

			if _, err := os.Lstat(filepath.Join(h.VersionsDir(), "escape.txt")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("install(8.5) wrote outside its staging folder: %v", err)
			}
		})
	}
}

// writeLayer writes text as the layer of minor in h.
func writeLayer(t *testing.T, h home.Home, minor, text string) {
	t.Helper()

	path, err := h.LayerPath(minor)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	writeFile(t, path, text)
}

func TestInstall_WritesNothingWithoutABuildToInstall(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t, fakeBuild(t, "8.4.16", "", commonDLLs()))

	h := newFolder(t, nil)
	_, err := installer(h, server).install(t.Context(), "8.5", noDownload(t), noOffer(t))

	if e, ok := errors.AsType[*phpbuild.NoBuildError](err); !ok || e.Minor != "8.5" {
		t.Errorf("install(8.5) without a build of 8.5 error = %v, want a *phpbuild.NoBuildError", err)
	}

	unreadable := New(h, Options{ProductVersion: readPatch, Client: download.New(download.Options{Retries: -1}), Sources: phpbuild.Sources{Downloads: server.URL + "missing/"}})
	_, err = unreadable.install(t.Context(), "8.5", noDownload(t), noOffer(t))

	if e, ok := errors.AsType[*downloadError](err); !ok || e.url != server.URL+"missing/" {
		t.Errorf("install(8.5) without an index error = %v, want a *downloadError of the index", err)
	}

	if _, err := os.Lstat(h.GlobalLayerPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("install(8.5) without a build wrote the global layer: %v", err)
	}

	assertNotInstalled(t, h, "8.5")
}

func TestInstall_StopsWhenItCannotTellWhatItDownloads(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	closed := errors.New("stderr is closed")

	server := phpbuildtest.NewServer(t, fakeBuild(t, "8.5.13", "", commonDLLs()))
	if _, err := installer(h, server).install(t.Context(), "8.5", func(string, string) error { return closed }, noOffer(t)); !errors.Is(err, closed) {
		t.Errorf("install(8.5) whose download line fails error = %v, want %v", err, closed)
	}

	assertNotInstalled(t, h, "8.5")
}

// refusingVolume stands in for the check of a volume that cannot hold
// junctions, like an exFAT drive.
func refusingVolume(dir string) error {
	return &platform.JunctionUnsupportedError{Folder: dir}
}

// assertNothingAsked fails when server saw a request for its index or for
// build.
func assertNothingAsked(t *testing.T, server *phpbuildtest.Server, build phpbuildtest.Build) {
	t.Helper()

	for _, path := range []string{"releases/", "releases/archives/", "releases/sha256sum.txt", "releases/releases.json", build.Path()} {
		if asked := server.Asked(path); asked != 0 {
			t.Errorf("the server got %d requests for %s, want none: install asks no source on a volume without junctions", asked, path)
		}
	}
}

// assertInstallRefused installs 8.5 in h, on a volume without junctions,
// and fails unless install stops with a *platform.JunctionUnsupportedError
// for h before it asks any source for anything.
func assertInstallRefused(t *testing.T, h home.Home) {
	t.Helper()

	build := fakeBuild(t, "8.5.13", "", commonDLLs())
	server := phpbuildtest.NewServer(t, build)
	s := New(h, Options{
		ProductVersion:      readPatch,
		CheckVCRuntime:      enoughRuntime,
		CheckJunctionVolume: refusingVolume,
		Client:              download.New(download.Options{Backoff: time.Millisecond}),
		Sources:             phpbuild.Sources{Downloads: server.URL},
	})

	_, err := s.install(t.Context(), "8.5", noDownload(t), noOffer(t))
	if unsupported, ok := errors.AsType[*platform.JunctionUnsupportedError](err); !ok || unsupported.Folder != h.Root() {
		t.Errorf("install(8.5) error = %v, want a *platform.JunctionUnsupportedError for %s", err, h.Root())
	}

	assertNothingAsked(t, server, build)
}

func TestInstall_AVolumeWithoutJunctionsStopsBeforeAnySourceIsAsked(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)

	assertInstallRefused(t, h)
	assertNotInstalled(t, h, "8.5")
}

func TestInstall_AVolumeWithoutJunctionsStopsAnInstallBesideAWorkingCurrent(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16"})
	activate(t, h, "8.4")

	assertInstallRefused(t, h)

	if _, err := os.Lstat(filepath.Join(h.VersionsDir(), "8.5")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of 8.5 exists after the refused install: %v", err)
	}

	assertNothingLeft(t, h)
	assertCurrent(t, h, "8.4")
}

func TestInstall_AFolderThatDoesNotExistYetIsCheckedAndNotMade(t *testing.T) {
	t.Parallel()

	h := home.New(filepath.Join(t.TempDir(), "phpv ñandú"), home.Options{})
	s := New(h, Options{ProductVersion: readPatch, CheckJunctionVolume: refusingVolume})

	if _, err := s.install(t.Context(), "8.5", noDownload(t), noOffer(t)); err == nil {
		t.Fatal("install(8.5) error = nil, want a *platform.JunctionUnsupportedError")
	}

	if _, err := os.Lstat(h.Root()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Lstat(%q) after the refused install error = %v, want fs.ErrNotExist: nothing is made on that volume", h.Root(), err)
	}
}
