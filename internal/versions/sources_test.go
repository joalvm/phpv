package versions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// fallbackService is installService with every source of a release: the
// listings and releases.json of server, and the two forms of mirror.
func fallbackService(h home.Home, server *phpbuildtest.Server, mirror *phpbuildtest.Mirror) func() (*Service, error) {
	return serviceOf(h, Options{
		ProductVersion: readPatch,
		CheckVCRuntime: enoughRuntime,
		Client:         download.New(download.Options{Backoff: time.Millisecond}),
		Sources: phpbuild.Sources{
			Downloads:    server.URL,
			ReleasesJSON: server.ReleasesJSONURL(),
			Mirrors:      []phpbuild.Mirror{{BaseURL: mirror.PerMinorURL, PerMinor: true}, {BaseURL: mirror.FlatURL}},
		},
	})
}

// sourceURLs returns the four URLs that build downloads from, in order:
// its official URL, its copy in archives/, and the two mirrors.
func sourceURLs(server *phpbuildtest.Server, mirror *phpbuildtest.Mirror, build phpbuildtest.Build) []string {
	return []string{
		server.URL + build.Path(),
		server.URL + "releases/archives/" + build.File(),
		mirror.PerMinorURL + "php8.5/" + build.File(),
		mirror.FlatURL + build.File(),
	}
}

// downloadsDown returns a downloads.php.net that is down, and a mirror that
// has the build, with the service of an empty phpv folder that uses both.
func downloadsDown(t *testing.T) (func() (*Service, error), []string) {
	t.Helper()

	build := fakeBuild(t, "8.5.13", "", commonDLLs())
	server := phpbuildtest.NewServer(t, build)
	mirror := phpbuildtest.NewMirror(t, build)

	for _, path := range []string{"releases/", "releases/archives/", "releases/sha256sum.txt", build.Path()} {
		server.Fail(path, phpbuildtest.Unavailable)
	}

	return fallbackService(newFolder(t, nil), server, mirror), sourceURLs(server, mirror, build)
}

func TestCommands_InstallSurvivesADownloadsPHPNetThatIsDown(t *testing.T) {
	t.Parallel()

	assertEnglish(t, func(t *testing.T) scene {
		t.Helper()

		service, _ := downloadsDown(t)

		return scene{service: service}
	}, "install", "8.5")
}

func TestCommands_InstallFromAMirrorGivesItsURLAsTheSourceAndTracesTheOthersOnlyWithVerbose(t *testing.T) {
	t.Parallel()

	service, urls := downloadsDown(t)

	document, _ := decodeJSON(t, runCommand(t, i18n.English, service, "install", "8.5", "--json")).(map[string]any)
	if document["source"] != urls[2] {
		t.Errorf("phpv install 8.5 --json gives the source %v, want the mirror %s", document["source"], urls[2])
	}

	service, _ = downloadsDown(t)

	quiet := runCommand(t, i18n.English, service, "install", "8.5")
	if strings.Contains(quiet.stderr, "http") {
		t.Errorf("phpv install 8.5 traced %q without --verbose, want no URL on stderr", quiet.stderr)
	}

	service, urls = downloadsDown(t)

	verbose := runCommand(t, i18n.English, service, "install", "8.5", "--verbose")
	for _, url := range urls[:3] {
		if !strings.Contains(verbose.stderr, url) {
			t.Errorf("phpv install 8.5 --verbose traced %q, want it to name %s", verbose.stderr, url)
		}
	}
}

func TestCommands_InstallFromSourcesThatAllFailNamesEveryURL(t *testing.T) {
	t.Parallel()

	build := fakeBuild(t, "8.5.13", "", commonDLLs())
	server := phpbuildtest.NewServer(t, build)
	mirror := phpbuildtest.NewMirror(t, build)
	server.Fail(build.Path(), phpbuildtest.Unavailable)
	mirror.Fail(mirror.PerMinorPath(build), phpbuildtest.WrongChecksum)
	mirror.Fail(mirror.FlatPath(build), phpbuildtest.Unavailable)

	h := newFolder(t, nil)
	urls := sourceURLs(server, mirror, build)

	got := runCommand(t, i18n.English, fallbackService(h, server, mirror), "install", "8.5", "--json")
	report := decodeError(t, got)

	if got.code != 1 || report.Code != "download_failed" || !strings.Contains(report.Message, urls[3]) {
		t.Errorf("phpv install 8.5 with every source down = exit %d, %+v, want exit 1, download_failed of %s", got.code, report, urls[3])
	}

	if hint := strings.Join(urls, ", "); !strings.Contains(report.Hint, hint) {
		t.Errorf("phpv install 8.5 with every source down gives the hint %q, want it to list %s", report.Hint, hint)
	}

	if _, err := os.Stat(filepath.Join(h.VersionsDir(), "8.5")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("phpv install 8.5 with every source down left its folder: %v", err)
	}

	assertNothingLeft(t, h)
}

// archived returns build as a build of releases/archives/, whose SPDX
// document is doc, or that has none when doc is nil.
func archived(build phpbuildtest.Build, doc []byte) phpbuildtest.Build {
	build.Archived = true
	build.SPDX = doc

	return build
}

func TestCommands_InstallOfAnArchivedBuildWithoutASumNeverReachesAMirror(t *testing.T) {
	t.Parallel()

	build := archived(fakeBuild(t, "8.5.13", "", commonDLLs()), nil)
	server := phpbuildtest.NewServer(t, build)
	mirror := phpbuildtest.NewMirror(t, build)
	server.Fail(build.Path(), phpbuildtest.Unavailable)

	got := runCommand(t, i18n.English, fallbackService(newFolder(t, nil), server, mirror), "install", "8.5", "--json")

	if code := decodeError(t, got).Code; got.code != 1 || code != "download_failed" {
		t.Errorf("phpv install 8.5 of an archived build that is down = exit %d, code %q, want exit 1, download_failed", got.code, code)
	}

	if asked := mirror.Asked(mirror.PerMinorPath(build)) + mirror.Asked(mirror.FlatPath(build)); asked != 0 {
		t.Errorf("phpv install 8.5 of an archived build without a sum asked a mirror %d times, want never", asked)
	}
}

func TestCommands_InstallOfAnArchivedBuildWhoseSPDXHasNoSumDownloadsNothing(t *testing.T) {
	t.Parallel()

	build := fakeBuild(t, "8.5.13", "", commonDLLs())
	build = archived(build, phpbuildtest.SPDX("php-8.5.12-nts-Win32-vs17-x64.zip", strings.Repeat("a", 64)))
	server := phpbuildtest.NewServer(t, build)
	mirror := phpbuildtest.NewMirror(t, build)

	got := runCommand(t, i18n.English, fallbackService(newFolder(t, nil), server, mirror), "install", "8.5", "--json")

	report := decodeError(t, got)
	if spdx := server.URL + build.Path() + ".spdx.json"; got.code != 1 || report.Code != "checksum_source" || !strings.Contains(report.Message, spdx) {
		t.Errorf("phpv install 8.5 with a useless SPDX document = exit %d, %+v, want exit 1, checksum_source of %s", got.code, report, spdx)
	}

	if asked := server.Asked(build.Path()); asked != 0 {
		t.Errorf("phpv install 8.5 with a useless SPDX document asked for the zip %d times, want never", asked)
	}
}

func TestCommands_InstallOfAReleaseWithoutAPublishedSumDownloadsNothing(t *testing.T) {
	t.Parallel()

	build := fakeBuild(t, "8.5.13", "", commonDLLs())
	build.Unlisted = true
	server := phpbuildtest.NewServer(t, build)
	mirror := phpbuildtest.NewMirror(t, build)
	h := newFolder(t, nil)

	got := runCommand(t, i18n.English, fallbackService(h, server, mirror), "install", "8.5", "--json")

	report := decodeError(t, got)
	if sums := server.URL + "releases/sha256sum.txt"; got.code != 1 || report.Code != "checksum_source" || !strings.Contains(report.Message, sums) {
		t.Errorf("phpv install 8.5 of a release without a sum = exit %d, %+v, want exit 1, checksum_source of %s", got.code, report, sums)
	}

	if asked := server.Asked(build.Path()); asked != 0 {
		t.Errorf("phpv install 8.5 of a release without a sum asked for the zip %d times, want never", asked)
	}

	assertNothingLeft(t, h)
}

func TestCommands_UpdateGivesTheSourceOfEachVersion(t *testing.T) {
	t.Parallel()

	builds := latestBuilds(t)
	h, _, server := outdatedFolder(t, builds...)
	mirror := phpbuildtest.NewMirror(t, builds...)
	server.Fail(builds[1].Path(), phpbuildtest.Unavailable)

	got := runCommand(t, i18n.English, fallbackService(h, server, mirror), "update", "--json")
	document, _ := decodeJSON(t, got).(map[string]any)
	versions, _ := document["versions"].([]any)

	var sources []any

	for _, version := range versions {
		fields, _ := version.(map[string]any)
		sources = append(sources, fields["source"])
	}

	want := []any{server.URL + builds[0].Path(), sourceURLs(server, mirror, builds[1])[2]}
	if diff := cmp.Diff(want, sources); diff != "" || got.code != 0 {
		t.Errorf("phpv update --json = exit %d, sources (-want +got):\n%s", got.code, diff)
	}
}

func TestSourcesFailed_ReadsAsAMismatchOnlyWhenEverySourceThatHasTheFileGaveOtherBytes(t *testing.T) {
	t.Parallel()

	mismatch := func(url string) download.SourceFailure {
		return download.SourceFailure{URL: url, Err: &download.ChecksumError{URL: url}}
	}
	down := download.SourceFailure{URL: "https://b.test/php.zip", Err: &download.StatusError{URL: "https://b.test/php.zip", Code: 503}}
	missing := download.SourceFailure{URL: "https://d.test/php.zip", Err: &download.StatusError{URL: "https://d.test/php.zip", Code: 404}}

	tests := []struct {
		name     string
		failures []download.SourceFailure
		want     console.UserError
	}{
		{
			name:     "every source gave other bytes",
			failures: []download.SourceFailure{mismatch("https://a.test/php.zip"), mismatch("https://c.test/php.zip")},
			want:     userError("checksum_mismatch", []any{"https://c.test/php.zip"}),
		},
		{
			name:     "one source does not have the file",
			failures: []download.SourceFailure{mismatch("https://a.test/php.zip"), missing},
			want:     userError("checksum_mismatch", []any{"https://a.test/php.zip"}),
		},
		{
			name:     "no source has the file",
			failures: []download.SourceFailure{missing},
			want: console.UserError{
				Code: "download_failed", MessageKey: "versions.download_failed", MessageArgs: []any{"https://d.test/php.zip"},
				HintKey: "versions.download_failed_sources_hint", HintArgs: []any{"https://d.test/php.zip"},
			},
		},
		{
			name:     "one source was down",
			failures: []download.SourceFailure{mismatch("https://a.test/php.zip"), down},
			want: console.UserError{
				Code: "download_failed", MessageKey: "versions.download_failed", MessageArgs: []any{"https://b.test/php.zip"},
				HintKey: "versions.download_failed_sources_hint", HintArgs: []any{"https://a.test/php.zip, https://b.test/php.zip"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tc.want, sourcesFailed(&download.SourcesError{Failures: tc.failures})); diff != "" {
				t.Errorf("sourcesFailed() (-want +got):\n%s", diff)
			}
		})
	}
}
