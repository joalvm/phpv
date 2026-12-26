package versions

import (
	"context"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// What phpv prints for a download that fails, in English.
const (
	downloadFailedHint = "Check the internet connection, and the proxy in HTTPS_PROXY, then try again"
	startupFailedHint  = "Fix what PHP names in your settings for every version or for PHP 8.4, then run the command again"
)

// threeOutdated is a phpv folder where 8.3.20, 8.4.15 and 8.5.12 are
// installed, 8.5 is active, and a composer.phar is there that tells no
// version: the builds hold a php.exe, which Composer runs on Windows only.
type threeOutdated struct {
	home   home.Home
	server *phpbuildtest.Server
	site   *composertest.Server

	// builds are the latest builds that server publishes, one for each
	// version, in the order of the versions.
	builds []phpbuildtest.Build
}

// outdatedThree returns the threeOutdated whose latest build of 8.4 has
// the php.ini of the extra text, so a text that PHP rejects fails the new
// 8.4 on its start.
func outdatedThree(t *testing.T, extra string) threeOutdated {
	t.Helper()

	h := newFolder(t, map[string]string{"8.3": "8.3.20", "8.4": "8.4.15", "8.5": "8.5.12"})
	activate(t, h, "8.5")
	writeGlobalLayer(t, h, "[extensions]\ncurl = true\n")
	writePhar(t, h, "stdout no version\n")

	builds := []phpbuildtest.Build{
		fakeBuild(t, "8.3.21", "", commonDLLs()),
		fakeBuild(t, "8.4.16", extra, commonDLLs()),
		fakeBuild(t, "8.5.13", "", commonDLLs()),
	}

	site := composertest.NewServer(t,
		composertest.Release{Version: "2.2.34", Path: "/lts/composer.phar"},
		composertest.Release{Version: "2.11.4"},
	)

	return threeOutdated{home: h, server: phpbuildtest.NewServer(t, builds...), site: site, builds: builds}
}

// service returns what builds the Service of the folder, whose
// downloads.php.net is the server and whose getcomposer.org is the site.
func (u threeOutdated) service() func() (*Service, error) {
	opts := composerOptions(u.home, u.site)
	opts.Sources = phpbuild.Sources{Downloads: u.server.URL}

	return serviceOf(u.home, opts)
}

// url returns the URL of the build of the version at index.
func (u threeOutdated) url(index int) string {
	return u.server.URL + u.builds[index].Path()
}

// failedDownload returns the message and the hint that phpv prints for the
// build at index when no source serves it: the last source that it tried
// is the copy in releases/archives/.
func (u threeOutdated) failedDownload(index int) (message, hint string) {
	archive := u.server.URL + "releases/archives/" + u.builds[index].File()

	return "Could not download " + archive, "phpv tried " + u.url(index) + ", " + archive + ". " + downloadFailedHint
}

// assertThreeOnDisk fails unless 8.3 and 8.5 have their latest patch,
// 8.4 has the patch that it had, 8.5 is active, and no run left anything
// in versions.
func assertThreeOnDisk(t *testing.T, u threeOutdated) {
	t.Helper()

	assertPatch(t, u.home, "8.3", "8.3.21")
	assertPatch(t, u.home, "8.4", "8.4.15")
	assertPatch(t, u.home, "8.5", "8.5.13")
	assertCurrent(t, u.home, "8.5")
	assertNothingLeft(t, u.home)
}

// updatedJSON is the JSON of a version that phpv update moved.
func updatedJSON(minor, from, to, source string) map[string]any {
	return map[string]any{
		"minor": minor, "from": from, "to": to, "status": "updated", "reason": "", "error": nil,
		"notices": []any{}, "repaired": false, "backup": nil, "aside_later": "", "source": source,
	}
}

func TestCommands_UpdateGoesOnPastAVersionWhoseDownloadFails(t *testing.T) {
	t.Parallel()

	u := outdatedThree(t, "")
	u.server.Fail(u.builds[1].Path(), phpbuildtest.ServerError)
	message, hint := u.failedDownload(1)

	got := runCommand(t, i18n.English, u.service(), "update", "--json")
	want := map[string]any{
		"versions": []any{
			updatedJSON("8.3", "8.3.20", "8.3.21", u.url(0)),
			map[string]any{
				"minor": "8.4", "from": "8.4.15", "to": "8.4.16", "status": "failed", "reason": "download_failed",
				"error":   map[string]any{"code": "download_failed", "message": message, "hint": hint},
				"notices": []any{}, "repaired": false, "backup": nil, "aside_later": "", "source": "",
			},
			updatedJSON("8.5", "8.5.12", "8.5.13", u.url(2)),
		},
		"vc_runtime": map[string]any{"needed": "14.40", "installed": "14.44", "enough": true, "outcome": ""},
		"composer":   map[string]any{"outcome": "updated", "from": "", "to": "2.11.4"},
	}

	if diff := cmp.Diff(want, decodeJSON(t, got)); diff != "" || got.code != 1 || got.stderr != "" {
		t.Errorf("phpv update --json with the build of 8.4 down = exit %d, stderr %q, (-want +got):\n%s", got.code, got.stderr, diff)
	}

	assertThreeOnDisk(t, u)
}

func TestCommands_UpdatePrintsALineForEachVersionAndTheErrorOfOneThatFailed(t *testing.T) {
	t.Parallel()

	assertLooks(t, func(t *testing.T) scene {
		t.Helper()

		u := outdatedThree(t, "")
		u.server.Fail(u.builds[1].Path(), phpbuildtest.ServerError)

		t.Cleanup(func() { assertThreeOnDisk(t, u) })

		return scene{service: u.service()}
	}, "update")
}

func TestCommands_UpdateOfOneVersionWhoseDownloadFailsPrintsItsErrorOnStderr(t *testing.T) {
	t.Parallel()

	u := outdatedThree(t, "")
	u.server.Fail(u.builds[1].Path(), phpbuildtest.ServerError)

	message, hint := u.failedDownload(1)
	tried := u.url(1) + ", " + u.server.URL + "releases/archives/" + u.builds[1].File()

	one := runCommand(t, i18n.English, u.service(), "update", "8.4")
	if want := consoletest.ErrorBlock(message, strings.Replace(hint, tried, consoletest.Piece(tried), 1)); one.code != 1 || !strings.HasSuffix(one.stderr, want) {
		t.Errorf("phpv update 8.4 with its build down = exit %d, stderr %q, want exit 1 and the line %q", one.code, one.stderr, want)
	}

	assertPatch(t, u.home, "8.4", "8.4.15")
	assertNothingLeft(t, u.home)
}

func TestCommands_UpdateWordsTheFailureOfAVersionAsUpdatingItAloneDoes(t *testing.T) {
	t.Parallel()

	u := outdatedThree(t, "phpv_test.startup_error = broken on purpose\n")

	all := runCommand(t, i18n.English, u.service(), "update", "--json")
	document, _ := decodeJSON(t, all).(map[string]any)
	versions, _ := document["versions"].([]any)

	if all.code != 1 || len(versions) != 3 {
		t.Fatalf("phpv update --json with the new 8.4 broken = %+v, want exit 1 and three versions", all)
	}

	failed, _ := versions[1].(map[string]any)
	one := decodeError(t, runCommand(t, i18n.English, u.service(), "update", "8.4", "--json"))

	if one.Code != "php_startup_failed" || failed["status"] != "failed" || failed["reason"] != "php_startup_failed" {
		t.Fatalf("phpv update 8.4 --json = error %+v and phpv update --json = 8.4 %+v, want php_startup_failed both", one, failed)
	}

	body := map[string]any{"code": one.Code, "message": one.Message, "hint": one.Hint}
	if diff := cmp.Diff(body, failed["error"]); diff != "" {
		t.Errorf("the error of 8.4 in phpv update --json, against that of phpv update 8.4 (-want +got):\n%s", diff)
	}

	if one.Hint != startupFailedHint {
		t.Errorf("the hint of php_startup_failed = %q, want %q", one.Hint, startupFailedHint)
	}

	assertUpdatedWithoutError(t, versions[0], versions[2])
}

// assertUpdatedWithoutError fails the test for each of versions, the JSON
// of versions of phpv update, that is not updated or holds an error.
func assertUpdatedWithoutError(t *testing.T, versions ...any) {
	t.Helper()

	for _, version := range versions {
		if entry, _ := version.(map[string]any); entry["status"] != "updated" || entry["error"] != nil {
			t.Errorf("version of phpv update --json = %+v, want it updated with no error", entry)
		}
	}
}

func TestCommands_UpdateOfOneVersionWhoseDownloadFailsIsTheErrorOfTheCommand(t *testing.T) {
	t.Parallel()

	u := outdatedThree(t, "")
	u.server.Fail(u.builds[1].Path(), phpbuildtest.ServerError)

	got := runCommand(t, i18n.English, u.service(), "update", "8.4", "--json")
	message, hint := u.failedDownload(1)
	want := errorBody{Code: "download_failed", Message: message, Hint: hint}

	if body := decodeError(t, got); got.code != 1 || body != want {
		t.Errorf("phpv update 8.4 --json with its build down = exit %d, error %+v, want exit 1 and %+v", got.code, body, want)
	}

	assertPatch(t, u.home, "8.4", "8.4.15")
	assertNothingLeft(t, u.home)
}

func TestCommands_UpdateStopsAtTheVersionWhoseDownloadTheUserInterrupts(t *testing.T) {
	t.Parallel()

	u := outdatedThree(t, "")

	// The second download is the one that the user interrupts.
	downloads := 0
	opts := composerOptions(u.home, u.site)
	opts.Sources = phpbuild.Sources{Downloads: u.server.URL}
	opts.Client = download.New(download.Options{Interruptible: func(ctx context.Context) (context.Context, context.CancelFunc) {
		held, cancel := context.WithCancel(ctx)

		if downloads++; downloads == 2 {
			cancel()
		}

		return held, cancel
	}})

	got := runCommand(t, i18n.English, serviceOf(u.home, opts), "update")
	if got.code != 1 || strings.Contains(got.stdout, "8.5.13") || strings.Contains(got.stdout, "DONE") {
		t.Errorf("phpv update that the user interrupts = exit %d, stdout %q, want exit 1 and no word of the versions after it", got.code, got.stdout)
	}

	assertPatch(t, u.home, "8.3", "8.3.21")
	assertPatch(t, u.home, "8.4", "8.4.15")
	assertPatch(t, u.home, "8.5", "8.5.12")
	assertNothingLeft(t, u.home)
}
