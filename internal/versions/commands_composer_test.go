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

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// composerFolder returns a phpv folder where PHP 8.5.13 is installed and
// active, and a fake getcomposer.org whose stable releases are 2.2.34 and
// 2.11.4.
func composerFolder(t *testing.T) (home.Home, *composertest.Server) {
	t.Helper()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})
	activate(t, h, "8.5")

	site := composertest.NewServer(t,
		composertest.Release{Version: "2.2.34", Path: "/lts/composer.phar"},
		composertest.Release{Version: "2.11.4"},
	)

	return h, site
}

// composerOptions returns the Options of a machine whose VC++ runtime
// serves every PHP and whose getcomposer.org is site.
func composerOptions(h home.Home, site *composertest.Server) Options {
	client := download.New(download.Options{Backoff: time.Millisecond})

	return Options{
		ProductVersion: readPatch,
		CheckVCRuntime: enoughRuntime,
		Client:         client,
		Composer:       composer.New(h, client, site.URL).WithClock(steppingClock()),
		Now:            steppingClock(),
	}
}

// writePhar writes content as the composer.phar of h.
func writePhar(t *testing.T, h home.Home, content string) {
	t.Helper()

	if err := os.MkdirAll(h.ComposerDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(h.ComposerPharPath(), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// installedComposer makes the PHP of 8.5 the fake PHP, and composer.phar a
// script that prints the version Composer prints for it. The fake is
// linked, never copied: a program that is written and run at once fails
// with "text file busy" on Linux.
func installedComposer(t *testing.T, h home.Home, version string) {
	t.Helper()

	// On Windows the fake PHP takes the place of the php.exe of the folder.
	// Elsewhere it goes beside it, under the name that a program has there.
	fake := phpexectest.Build(t)
	path := filepath.Join(h.VersionsDir(), "8.5", filepath.Base(fake))

	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}

	if err := os.Link(fake, path); err != nil {
		t.Fatalf("link the fake PHP as the PHP of 8.5: %v", err)
	}

	writePhar(t, h, "stdout Composer version "+version+" 2026-12-09 16:36:26\n")
}

func TestCommands_InstallOffersComposerWhenItsPharIsMissing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		typed *string
		args  []string

		// downloaded tells whether Composer is installed after the run, and
		// asked whether phpv asked.
		downloaded, asked bool
	}{
		{name: "no_terminal_asks_nothing"},
		{name: "answer_yes", typed: typed("y\n"), downloaded: true, asked: true},
		{name: "enter_answers_yes", typed: typed("\n"), downloaded: true, asked: true},
		{name: "answer_no", typed: typed("n\n"), asked: true},
		{name: "end_of_input", typed: typed(""), asked: true},
		{name: "yes_flag_asks_nothing", args: []string{"--yes"}, downloaded: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, site := composerFolder(t)

			got := runInTerminal(t, i18n.English, tc.typed, serviceOf(h, composerOptions(h, site)), append([]string{"install", "8.5"}, tc.args...)...)

			installed := strings.Contains(collapsed(got.stdout), "DONE Composer 2.11.4 installed.")
			if asked := strings.Contains(got.stderr, "Composer is not installed. Install it now? [yes/no]"); got.code != 0 || installed != tc.downloaded || asked != tc.asked {
				t.Errorf("phpv install 8.5 %q = %+v, want exit 0, Composer installed %v and the question asked %v", tc.args, got, tc.downloaded, tc.asked)
			}

			if _, err := os.Stat(h.ComposerPharPath()); (err == nil) != tc.downloaded {
				t.Errorf("composer.phar after phpv install 8.5 %q: %v, want it installed: %v", tc.args, err, tc.downloaded)
			}

			if requests := len(site.Requests()); (requests > 0) != tc.downloaded {
				t.Errorf("phpv install 8.5 %q sent %d requests to getcomposer.org, want some only when it installs", tc.args, requests)
			}
		})
	}
}

func TestCommands_InstallAsksNothingWhenComposerIsThere(t *testing.T) {
	t.Parallel()

	h, site := composerFolder(t)
	writePhar(t, h, "a phar")

	got := runInTerminal(t, i18n.English, typed("y\n"), serviceOf(h, composerOptions(h, site)), "install", "8.5")
	if got.stderr != "" || got.code != 0 || strings.Contains(got.stdout, "Composer") || len(site.Requests()) != 0 {
		t.Errorf("phpv install 8.5 with composer.phar = %+v, %d requests, want nothing of Composer and no request", got, len(site.Requests()))
	}
}

func TestCommands_InstallOfANewVersionOffersComposerAfterIt(t *testing.T) {
	t.Parallel()

	assertEnglish(t, func(t *testing.T) scene {
		t.Helper()

		h := newFolder(t, nil)
		site := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
		php := phpbuildtest.NewServer(t, completeBuild(t))

		opts := composerOptions(h, site)
		opts.Sources = phpbuild.Sources{Downloads: php.URL}

		return scene{service: serviceOf(h, opts)}
	}, "install", "8.5", "--yes")
}

func TestCommands_InstallSaysWhatItDidWithComposerInSpanish(t *testing.T) {
	t.Parallel()

	h, site := composerFolder(t)

	got := runInTerminal(t, "es", typed("s\n"), serviceOf(h, composerOptions(h, site)), "install", "8.5")
	if line := "LISTO Composer 2.11.4 instalado."; got.code != 0 || !strings.Contains(collapsed(got.stdout), line) ||
		!strings.Contains(got.stderr, "Composer no está instalado. ¿Instalarlo ahora? [sí/no]") {
		t.Errorf("phpv install 8.5 in Spanish = %+v, want exit 0, %q on stdout and the question in Spanish", got, line)
	}
}

func TestCommands_InstallWarnsOfAComposerItCannotInstallAndExitsZero(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		fail    func(site *composertest.Server)
		message func(site *composertest.Server) string
	}{
		{name: "release_list_down", fail: func(site *composertest.Server) { site.Fail("/versions", composertest.ServerError) },
			message: func(site *composertest.Server) string { return "Could not download " + site.URL + "/versions." }},
		{name: "wrong_checksum", fail: func(site *composertest.Server) {
			site.Fail("/download/2.11.4/composer.phar", composertest.WrongChecksum)
		}, message: func(site *composertest.Server) string {
			return site.URL + "/download/2.11.4/composer.phar does not match its SHA-256 checksum."
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, site := composerFolder(t)
			tc.fail(site)

			got := runCommand(t, i18n.English, serviceOf(h, composerOptions(h, site)), "install", "8.5", "--yes")
			if line := "WARNING " + tc.message(site) + " → Try again with phpv install composer"; got.code != 0 || got.stderr != "" ||
				!strings.Contains(collapsed(got.stdout), line) {
				t.Errorf("phpv install 8.5 --yes with a failed Composer = %+v, want exit 0, nothing on stderr and %q on stdout", got, line)
			}

			if _, err := os.Stat(h.ComposerPharPath()); err == nil {
				t.Errorf("composer.phar exists after a failed install of Composer")
			}
		})
	}
}

func TestCommands_InstallHoldsWhatItDidWithComposerInTheJSONResult(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		args  []string
		setup func(t *testing.T, h home.Home, site *composertest.Server)
		want  map[string]any
	}{
		{name: "no_answer_is_no", want: map[string]any{"outcome": "refused", "version": ""}},
		{name: "yes_flag_installs", args: []string{"--yes"}, want: map[string]any{"outcome": "installed", "version": "2.11.4"}},
		{name: "composer_there", args: []string{"--yes"}, want: map[string]any{"outcome": "present", "version": ""},
			setup: func(t *testing.T, h home.Home, _ *composertest.Server) { t.Helper(); writePhar(t, h, "a phar") }},
		{name: "failed_download", args: []string{"--yes"}, want: map[string]any{"outcome": "failed", "version": ""},
			setup: func(_ *testing.T, _ home.Home, site *composertest.Server) {
				site.Fail("/versions", composertest.ServerError)
			}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, site := composerFolder(t)
			if tc.setup != nil {
				tc.setup(t, h, site)
			}

			args := append([]string{"install", "8.5", "--json"}, tc.args...)
			got := runInTerminal(t, i18n.English, typed("y\n"), serviceOf(h, composerOptions(h, site)), args...)

			document, ok := decodeJSON(t, got).(map[string]any)
			if !ok || got.code != 0 || got.stderr != "" {
				t.Fatalf("phpv %q = %+v, want one JSON object and nothing on stderr", args, got)
			}

			if diff := cmp.Diff(tc.want, document["composer"]); diff != "" {
				t.Errorf("phpv %q composer (-want +got):\n%s", args, diff)
			}
		})
	}
}
