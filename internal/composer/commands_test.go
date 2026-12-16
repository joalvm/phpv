package composer

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
)

// commandRun is one run of a composer command.
type commandRun struct {
	stdout string
	stderr string
	code   int
}

// runCommand runs a composer command the way app runs it: under the phpv
// root command, with the console in the mode that --json chooses, stdin
// no terminal, and every error reported through ErrorTable. app puts the
// tables of versions and phpini before it, and its tests cover those.
func runCommand(t *testing.T, lang i18n.Lang, service func() (*Service, error), args ...string) commandRun {
	t.Helper()

	return execute(t, lang, console.Options{}, service, args...)
}

// execute is runCommand with the options of the console that the caller
// sets: the color of a look, for one.
func execute(t *testing.T, lang i18n.Lang, opts console.Options, service func() (*Service, error), args ...string) commandRun {
	t.Helper()

	translator, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer

	opts.Stdout, opts.Stderr, opts.Translator = &stdout, &stderr, translator
	opts.Stdin = strings.NewReader("")
	opts.JSON = slices.Contains(args, "--json")
	opts.Verbose = slices.Contains(args, "--verbose")

	out := console.New(opts)

	root := &cobra.Command{Use: "phpv", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("verbose", false, "")
	root.AddCommand(Commands(translator, out, service)...)
	root.SetOut(&stdout)
	root.SetArgs(args)

	code := out.Report(root.Execute(), ErrorTable())

	return commandRun{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

// serviceOf returns what builds the Service of h that downloads from the
// server at baseURL, as app hands it to Commands.
func serviceOf(h home.Home, baseURL string) func() (*Service, error) {
	return func() (*Service, error) {
		return newService(h, baseURL), nil
	}
}

// decodeJSON decodes the one JSON document of a run.
func decodeJSON(t *testing.T, got commandRun) any {
	t.Helper()

	var document any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("decode %q: %v", got.stdout, err)
	}

	return document
}

// errorBody is the error of a --json run.
type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
}

// decodeError decodes the error that a --json run printed.
func decodeError(t *testing.T, got commandRun) errorBody {
	t.Helper()

	var document struct {
		Error errorBody `json:"error"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("decode %q: %v", got.stdout, err)
	}

	return document.Error
}

func TestCommands_InstallPrintsTheStepOfTheDownloadAndTheReleaseItWrote(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.2.34", Path: "/lts/composer.phar"}, composertest.Release{Version: "2.11.4"})

	assertLooks(t, func(t *testing.T) func() (*Service, error) {
		t.Helper()

		return serviceOf(newHome(t), server.URL)
	}, "composer", "install")
}

func TestCommands_InstallShowsTheURLItDownloadsOnlyWithVerbose(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	url := server.URL + "/download/2.11.4/composer.phar"

	quiet := runCommand(t, i18n.English, serviceOf(newHome(t), server.URL), "composer", "install")
	if quiet.stderr != "" {
		t.Errorf("phpv composer install printed %q on stderr, want nothing", quiet.stderr)
	}

	loud := runCommand(t, i18n.English, serviceOf(newHome(t), server.URL), "composer", "install", "--verbose")
	if !strings.Contains(collapsed(loud.stderr), url) {
		t.Errorf("phpv composer install --verbose printed %q on stderr, want %s", loud.stderr, url)
	}
}

func TestCommands_InstallPrintsItsDocumentWithJSON(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	h := newHome(t)
	service := serviceOf(h, server.URL)

	first := runCommand(t, i18n.English, service, "composer", "install", "--json")
	want := map[string]any{"version": "2.11.4", "path": h.ComposerPharPath(), "already_installed": false}

	if diff := cmp.Diff(want, decodeJSON(t, first)); diff != "" || first.stderr != "" || first.code != 0 {
		t.Errorf("phpv composer install --json = exit %d, stderr %q, (-want +got):\n%s", first.code, first.stderr, diff)
	}

	second := runCommand(t, i18n.English, service, "composer", "install", "--json")
	want = map[string]any{"version": "", "path": h.ComposerPharPath(), "already_installed": true}

	if diff := cmp.Diff(want, decodeJSON(t, second)); diff != "" || second.stderr != "" || second.code != 0 {
		t.Errorf("a second phpv composer install --json = exit %d, stderr %q, (-want +got):\n%s", second.code, second.stderr, diff)
	}
}

func TestCommands_InstallSaysThatComposerIsThereAndNamesUpdate(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	installed := func(t *testing.T) func() (*Service, error) {
		t.Helper()

		h := newHome(t)
		if err := os.MkdirAll(h.ComposerDir(), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(h.ComposerPharPath(), []byte("a composer.phar"), 0o600); err != nil {
			t.Fatal(err)
		}

		return serviceOf(h, server.URL)
	}

	assertIn(t, consoletest.Looks()[:1], installed, "composer", "install")

	spanish := runCommand(t, "es", installed(t), "composer", "install")
	if line := "LISTO Composer ya está instalado. Su última versión: phpv composer update"; spanish.code != 0 || collapsed(spanish.stdout) != line {
		t.Errorf("phpv composer install with composer.phar in Spanish = %+v, want %q", spanish, line)
	}

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("the server got %v, want no request", requests)
	}
}

func TestCommands_EachErrorHasItsCodeTextsAndExitCode(t *testing.T) {
	t.Parallel()

	release := composertest.Release{Version: "2.11.4"}

	tests := []struct {
		name    string
		prepare func(server *composertest.Server)
		code    string
		url     string
	}{
		{
			name:    "release_list_broken",
			prepare: func(s *composertest.Server) { s.Serve("/versions", `{"stable":[]}`) },
			code:    "composer_releases_invalid",
			url:     "/versions",
		},
		{
			name:    "checksum_broken",
			prepare: func(s *composertest.Server) { s.Serve(release.URLPath()+".sha256sum", "no sum") },
			code:    "composer_releases_invalid",
			url:     release.URLPath() + ".sha256sum",
		},
		{
			name:    "release_list_down",
			prepare: func(s *composertest.Server) { s.Fail("/versions", composertest.ServerError) },
			code:    "download_failed",
			url:     "/versions",
		},
		{
			name:    "file_down",
			prepare: func(s *composertest.Server) { s.Fail(release.URLPath(), composertest.ServerError) },
			code:    "download_failed",
			url:     release.URLPath(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := composertest.NewServer(t, release)
			tc.prepare(server)

			service := serviceOf(newHome(t), server.URL)
			english := runCommand(t, i18n.English, service, "composer", "install", "--json")
			spanish := runCommand(t, "es", service, "composer", "install")

			assertInstallError(t, english, spanish, tc.code, server.URL+tc.url)
		})
	}
}

// assertInstallError fails unless a failed phpv composer install, run
// with --json in English and as text in Spanish, exited with code 1 and
// the error code, named url in its message, and read in each language
// from the translation files.
func assertInstallError(t *testing.T, english, spanish commandRun, code, url string) {
	t.Helper()

	got := decodeError(t, english)
	if got.Code != code || !strings.Contains(got.Message, url) || english.code != 1 {
		t.Errorf("phpv composer install --json = exit %d, error %+v, want exit 1, code %s and a message that names %s", english.code, got, code, url)
	}

	if spanish.code != 1 || !strings.Contains(spanish.stderr, url) || spanish.stdout != "" {
		t.Errorf("phpv composer install in Spanish = exit %d, stdout %q, stderr %q, want exit 1 and the URL on stderr", spanish.code, spanish.stdout, spanish.stderr)
	}

	assertTexts(t, code, got.Message, got.Hint, spanish.stderr)

	if strings.Contains(spanish.stderr, got.Message) {
		t.Errorf("the Spanish error %q repeats the English message %q", spanish.stderr, got.Message)
	}
}

// assertTexts fails on an empty text, and on the key of the error code
// printed in place of its missing text.
func assertTexts(t *testing.T, code string, texts ...string) {
	t.Helper()

	for _, text := range texts {
		if text == "" || strings.Contains(text, "composer."+code) {
			t.Errorf("phpv composer install prints %q, want a text of the translation files", text)
		}
	}
}

func TestCommands_BadUsageExitsWithCode2(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	service := serviceOf(newHome(t), server.URL)

	tests := []struct {
		name string
		args []string
	}{
		{name: "argument_for_install", args: []string{"composer", "install", "extra"}},
		{name: "unknown_subcommand", args: []string{"composer", "frobnicate"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runCommand(t, i18n.English, service, append(tc.args, "--json")...)
			if body := decodeError(t, got); got.code != 2 || body.Code != "usage" || body.Hint == "" {
				t.Errorf("phpv %v = exit %d, error %+v, want exit 2 and code usage", tc.args, got.code, body)
			}
		})
	}

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("the server got %v, want no request: a bad usage does no work", requests)
	}
}

func TestCommands_TheGroupAlonePrintsItsHelp(t *testing.T) {
	t.Parallel()

	for _, lang := range []i18n.Lang{i18n.English, "es"} {
		service := func() (*Service, error) {
			t.Errorf("the help in %s built the Service, want it to need no phpv folder", lang)

			return nil, errors.New("the help built the Service")
		}

		got := runCommand(t, lang, service, "composer")
		if got.code != 0 || got.stderr != "" || !strings.Contains(got.stdout, "install") || strings.Contains(got.stdout, "composer_") {
			t.Errorf("phpv composer in %s = exit %d, stdout %q, stderr %q, want the help, with install", lang, got.code, got.stdout, got.stderr)
		}
	}
}

func TestCommands_InstallStopsWhenThePhpvFolderIsUnknown(t *testing.T) {
	t.Parallel()

	service := func() (*Service, error) { return nil, errors.New("no phpv folder") }

	if got := runCommand(t, i18n.English, service, "composer", "install"); got.code != 1 || got.stdout != "" {
		t.Errorf("phpv composer install without a phpv folder = exit %d, stdout %q, want exit 1 and nothing on stdout", got.code, got.stdout)
	}
}
