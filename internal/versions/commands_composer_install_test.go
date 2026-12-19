package versions

import (
	"errors"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
)

// untranslated finds the key of a text that no translation file holds, like
// composer.download_failed, in what a command printed. A URL does not match,
// for no word of a URL has an underscore after its dot.
var untranslated = regexp.MustCompile(`\b(composer|versions)\.[a-z]+_`)

// installing is what phpv install composer prints, in Spanish with the
// whitespace collapsed, when it begins the download of composer.phar.
const installing = "INFO Instalando Composer."

// assertNothingInstalled fails when composer.phar or the launcher exists in
// h: a failed phpv install composer leaves neither.
func assertNothingInstalled(t *testing.T, h home.Home) {
	t.Helper()

	for _, path := range []string{h.ComposerPharPath(), h.LauncherPath()} {
		if _, err := os.Lstat(path); err == nil {
			t.Errorf("%s exists after a failed phpv install composer, want it missing", path)
		}
	}
}

// composerInstallScene is a phpv folder with no Composer and a
// getcomposer.org that publishes 2.11.4: the machine of the approved screen
// install-composer. Its download takes 1.6 seconds: the drawing shows the
// time in seconds, and a download under one second prints in milliseconds.
func composerInstallScene(t *testing.T) scene {
	t.Helper()

	h := newFolder(t, nil)
	site := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	options := composerOptions(h, site)
	options.Composer = composer.New(h, download.New(download.Options{Backoff: time.Millisecond}), site.URL).WithClock(slowClock())

	return scene{service: serviceOf(h, options)}
}

// slowClock is steppingClock with a step of 1.6 seconds.
func slowClock() func() time.Time {
	var calls atomic.Int64

	return func() time.Time {
		return clockStart().Add(time.Duration(calls.Add(1)) * 1600 * time.Millisecond)
	}
}

func TestScreens_InstallComposer(t *testing.T) {
	t.Parallel()

	assertScreen(t, "install-composer", composerInstallScene, "install", "composer")
}

func TestCommands_InstallComposerPrintsTheStepsAndTheReleaseItWrote(t *testing.T) {
	t.Parallel()

	site := composertest.NewServer(t, composertest.Release{Version: "2.2.34", Path: "/lts/composer.phar"}, composertest.Release{Version: "2.11.4"})

	assertLooks(t, func(t *testing.T) scene {
		t.Helper()

		h := newFolder(t, nil)

		return scene{service: serviceOf(h, composerOptions(h, site))}
	}, "install", "composer")
}

func TestCommands_InstallComposerShowsTheURLItDownloadsOnlyWithVerbose(t *testing.T) {
	t.Parallel()

	site := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	url := site.URL + "/download/2.11.4/composer.phar"

	quiet := runCommand(t, i18n.English, composerInstallScene(t).service, "install", "composer")
	if quiet.stderr != "" {
		t.Errorf("phpv install composer printed %q on stderr, want nothing", quiet.stderr)
	}

	h := newFolder(t, nil)

	loud := runCommand(t, i18n.English, serviceOf(h, composerOptions(h, site)), "install", "composer", "--verbose")
	if !strings.Contains(collapsed(loud.stderr), url) {
		t.Errorf("phpv install composer --verbose printed %q on stderr, want %s", loud.stderr, url)
	}
}

func TestCommands_InstallComposerPrintsItsDocumentWithJSON(t *testing.T) {
	t.Parallel()

	h, site := composerFolder(t)
	service := serviceOf(h, composerOptions(h, site))

	first := runCommand(t, i18n.English, service, "install", "composer", "--json")
	want := map[string]any{"version": "2.11.4", "path": h.ComposerPharPath(), "already_installed": false}

	if diff := cmp.Diff(want, decodeJSON(t, first)); diff != "" || first.stderr != "" || first.code != 0 {
		t.Errorf("phpv install composer --json = exit %d, stderr %q, (-want +got):\n%s", first.code, first.stderr, diff)
	}

	second := runCommand(t, i18n.English, service, "install", "composer", "--json")
	want = map[string]any{"version": "", "path": h.ComposerPharPath(), "already_installed": true}

	if diff := cmp.Diff(want, decodeJSON(t, second)); diff != "" || second.stderr != "" || second.code != 0 {
		t.Errorf("a second phpv install composer --json = exit %d, stderr %q, (-want +got):\n%s", second.code, second.stderr, diff)
	}
}

func TestCommands_InstallComposerSaysThatItIsThereAndNamesUpdate(t *testing.T) {
	t.Parallel()

	h, site := composerFolder(t)
	writePhar(t, h, "a composer.phar")

	service := serviceOf(h, composerOptions(h, site))

	assertEnglish(t, func(t *testing.T) scene {
		t.Helper()

		return scene{service: service}
	}, "install", "composer")

	spanish := runCommand(t, "es", service, "install", "composer")
	if line := "LISTO Composer ya está instalado. Su última versión: phpv update"; spanish.code != 0 || collapsed(spanish.stdout) != line {
		t.Errorf("phpv install composer with composer.phar in Spanish = %+v, want %q", spanish, line)
	}

	if requests := site.Requests(); len(requests) != 0 {
		t.Errorf("the server got %v, want no request", requests)
	}

	if data, err := os.ReadFile(h.ComposerPharPath()); err != nil || string(data) != "a composer.phar" {
		t.Errorf("composer.phar after phpv install composer = %q, %v, want it as it was", data, err)
	}
}

func TestCommands_InstallComposerEndsEachFailureWithItsCodeTextsAndExitCode(t *testing.T) {
	t.Parallel()

	release := composertest.Release{Version: "2.11.4"}

	tests := []struct {
		name    string
		prepare func(site *composertest.Server)
		code    string
		path    string
		// info is what phpv prints before the error: INFO, when the download
		// of composer.phar began.
		info string
	}{
		{name: "release_list_broken", prepare: func(s *composertest.Server) { s.Serve("/versions", `{"stable":[]}`) }, code: "composer_releases_invalid", path: "/versions"},
		{name: "checksum_broken", prepare: func(s *composertest.Server) { s.Serve(release.URLPath()+".sha256sum", "no sum") }, code: "composer_releases_invalid", path: release.URLPath() + ".sha256sum"},
		{name: "release_list_down", prepare: func(s *composertest.Server) { s.Fail("/versions", composertest.ServerError) }, code: "download_failed", path: "/versions"},
		{name: "file_down", prepare: func(s *composertest.Server) { s.Fail(release.URLPath(), composertest.ServerError) }, code: "download_failed", path: release.URLPath(), info: installing},
		{name: "file_wrong_checksum", prepare: func(s *composertest.Server) { s.Fail(release.URLPath(), composertest.WrongChecksum) }, code: "checksum_mismatch", path: release.URLPath(), info: installing},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, nil)
			site := composertest.NewServer(t, release)
			tc.prepare(site)

			service := serviceOf(h, composerOptions(h, site))
			english := runCommand(t, i18n.English, service, "install", "composer", "--json")
			spanish := runCommand(t, "es", service, "install", "composer")
			got := decodeError(t, english)

			if english.code != 1 || got.Code != tc.code || !strings.Contains(got.Message, site.URL+tc.path) {
				t.Errorf("phpv install composer --json = exit %d, error %+v, want exit 1, code %s and a message that names %s", english.code, got, tc.code, site.URL+tc.path)
			}

			if key := untranslated.FindString(spanish.stderr + got.Message + got.Hint); key != "" {
				t.Errorf("phpv install composer prints the key %q in place of its text", key)
			}

			if spanish.code != 1 || collapsed(spanish.stdout) != tc.info || strings.Contains(spanish.stderr, got.Message) {
				t.Errorf("phpv install composer in Spanish = exit %d, stdout %q, stderr %q, want exit 1, stdout %q and the error in Spanish", spanish.code, spanish.stdout, spanish.stderr, tc.info)
			}

			assertNothingInstalled(t, h)
		})
	}
}

func TestCommands_InstallTakesComposerExactlyAndNothingElseThatIsNoVersion(t *testing.T) {
	t.Parallel()

	h, site := composerFolder(t)
	service := serviceOf(h, composerOptions(h, site))

	tests := []struct {
		name string
		args []string
		code string
	}{
		{name: "another_case", args: []string{"install", "Composer"}, code: "version_invalid"},
		{name: "another_word", args: []string{"install", "composer.phar"}, code: "version_invalid"},
		{name: "composer_and_a_version", args: []string{"install", "composer", "8.5"}, code: "usage"},
		{name: "no_argument", args: []string{"install"}, code: "usage"},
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

	if requests := site.Requests(); len(requests) != 0 {
		t.Errorf("the server got %v, want no request: a bad usage does no work", requests)
	}

	if _, err := os.Lstat(h.ComposerPharPath()); err == nil {
		t.Errorf("composer.phar exists after a bad usage of phpv install, want it missing")
	}
}

func TestCommands_InstallComposerStopsWhenThePhpvFolderIsUnknown(t *testing.T) {
	t.Parallel()

	service := func() (*Service, error) { return nil, errors.New("no phpv folder") }

	if got := runCommand(t, i18n.English, service, "install", "composer"); got.code != 1 || got.stdout != "" {
		t.Errorf("phpv install composer without a phpv folder = exit %d, stdout %q, want exit 1 and nothing on stdout", got.code, got.stdout)
	}
}
