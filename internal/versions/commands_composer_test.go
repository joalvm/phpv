package versions

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// composerQuestion is what phpv install asks, with the choices of English and
// the line of the arrow that waits for the answer.
func composerQuestion() string {
	return consoletest.Question("Composer is not installed; install it now?", "[yes/no]")
}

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
		Composer:       composer.New(h, client, site.URL),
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

	dir := filepath.Join(h.VersionsDir(), "8.5")
	if err := os.Remove(filepath.Join(dir, "php.exe")); err != nil {
		t.Fatal(err)
	}

	fake := phpexectest.Build(t)
	if err := os.Link(fake, filepath.Join(dir, filepath.Base(fake))); err != nil {
		t.Fatalf("link the fake PHP as the PHP of 8.5: %v", err)
	}

	writePhar(t, h, "stdout Composer version "+version+" 2026-12-09 16:36:26\n")
}

// composerDownloading is the line that tells the download of release.
func composerDownloading(site *composertest.Server, version string) string {
	return "Downloading " + site.URL + "/download/" + version + "/composer.phar.\n"
}

func TestCommands_InstallOffersComposerWhenItsPharIsMissing(t *testing.T) {
	t.Parallel()

	const installed = "PHP 8.5.13 is already installed. Run phpv update 8.5 to get its latest patch.\n"

	tests := []struct {
		name       string
		typed      *string
		args       []string
		stdout     string
		stderr     func(site *composertest.Server) string
		downloaded bool
	}{
		{name: "no_terminal_asks_nothing"},
		{name: "answer_yes", typed: typed("y\n"), stdout: "Installed Composer 2.11.4.\n", downloaded: true,
			stderr: func(site *composertest.Server) string {
				return composerQuestion() + composerDownloading(site, "2.11.4")
			}},
		{name: "enter_answers_yes", typed: typed("\n"), stdout: "Installed Composer 2.11.4.\n", downloaded: true,
			stderr: func(site *composertest.Server) string {
				return composerQuestion() + composerDownloading(site, "2.11.4")
			}},
		{name: "answer_no", typed: typed("n\n"), stderr: func(*composertest.Server) string { return composerQuestion() }},
		{name: "end_of_input", typed: typed(""), stderr: func(*composertest.Server) string { return composerQuestion() + "\n" }},
		{name: "yes_flag_asks_nothing", args: []string{"--yes"}, stdout: "Installed Composer 2.11.4.\n", downloaded: true,
			stderr: func(site *composertest.Server) string { return composerDownloading(site, "2.11.4") }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, site := composerFolder(t)
			want := commandRun{stdout: installed + tc.stdout}

			if tc.stderr != nil {
				want.stderr = tc.stderr(site)
			}

			got := runInTerminal(t, i18n.English, tc.typed, serviceOf(h, composerOptions(h, site)), append([]string{"install", "8.5"}, tc.args...)...)
			if got != want {
				t.Errorf("phpv install 8.5 %q = %+v, want %+v", tc.args, got, want)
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
	want := commandRun{stdout: "PHP 8.5.13 is already installed. Run phpv update 8.5 to get its latest patch.\n"}

	if got != want || len(site.Requests()) != 0 {
		t.Errorf("phpv install 8.5 with composer.phar = %+v, %d requests, want %+v and none", got, len(site.Requests()), want)
	}
}

func TestCommands_InstallOfANewVersionOffersComposerAfterIt(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	site := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	build := fakeBuild(t, "8.5.13", "", commonDLLs())
	php := phpbuildtest.NewServer(t, build)

	opts := composerOptions(h, site)
	opts.Sources = phpbuild.Sources{Downloads: php.URL}

	got := runCommand(t, i18n.English, serviceOf(h, opts), "install", "8.5", "--yes")
	want := commandRun{
		stdout: "Installed PHP 8.5.13 in " + filepath.Join(h.VersionsDir(), "8.5") + ".\n" +
			"PHP 8.5 is the active version now.\nInstalled Composer 2.11.4.\n",
		stderr: "Downloading " + php.URL + build.Path() + ".\n" +
			"PHP 8.5 skips intl, which the global layer turns on: its build has no php_intl.dll.\n" +
			composerDownloading(site, "2.11.4"),
	}

	if got != want {
		t.Errorf("phpv install 8.5 --yes = %+v, want %+v", got, want)
	}
}

func TestCommands_InstallSaysWhatItDidWithComposerInSpanish(t *testing.T) {
	t.Parallel()

	h, site := composerFolder(t)

	got := runInTerminal(t, "es", typed("s\n"), serviceOf(h, composerOptions(h, site)), "install", "8.5")
	want := commandRun{
		stdout: "PHP 8.5.13 ya está instalada. Ejecuta phpv update 8.5 para obtener su último parche.\nComposer 2.11.4 instalado.\n",
		stderr: consoletest.Question("Composer no está instalado; ¿instalarlo ahora?", "[sí/no]") + "Descargando " + site.URL + "/download/2.11.4/composer.phar.\n",
	}

	if got != want {
		t.Errorf("phpv install 8.5 in Spanish = %+v, want %+v", got, want)
	}
}

func TestCommands_InstallWarnsOfAComposerItCannotInstallAndExitsZero(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		fail   func(site *composertest.Server)
		stderr func(site *composertest.Server) string
	}{
		{name: "release_list_down", fail: func(site *composertest.Server) { site.Fail("/versions", composertest.ServerError) },
			stderr: func(site *composertest.Server) string {
				return consoletest.Explained("Could not download " + site.URL + "/versions")
			}},
		{name: "wrong_checksum", fail: func(site *composertest.Server) {
			site.Fail("/download/2.11.4/composer.phar", composertest.WrongChecksum)
		},
			stderr: func(site *composertest.Server) string {
				return composerDownloading(site, "2.11.4") +
					consoletest.Explained(site.URL+"/download/2.11.4/composer.phar does not match its SHA-256 checksum")
			}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, site := composerFolder(t)
			tc.fail(site)

			args := []string{"install", "8.5", "--yes"}
			got := runCommand(t, i18n.English, serviceOf(h, composerOptions(h, site)), args...)
			want := commandRun{
				stdout: "PHP 8.5.13 is already installed. Run phpv update 8.5 to get its latest patch.\n",
				stderr: tc.stderr(site) + "phpv left Composer as it was. Run phpv composer install to try again.\n",
			}

			if got != want {
				t.Errorf("phpv %q with a failed Composer = %+v, want %+v", args, got, want)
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
