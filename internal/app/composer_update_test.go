package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// pharPath returns the path of the composer.phar of m.
func (m machine) pharPath() string {
	return filepath.Join(m.root, "composer", "composer.phar")
}

// withActivePHP makes the fake PHP the PHP of version minor of m, and
// activates it, as phpv use does. It links the fake, never copies it: a
// program that is written and run at once fails with "text file busy" on
// Linux.
func withActivePHP(t *testing.T, m machine, minor string) machine {
	t.Helper()

	folder := m.version(minor)
	if err := os.MkdirAll(folder, 0o750); err != nil {
		t.Fatal(err)
	}

	fake := phpexectest.Build(t)

	if err := os.Link(fake, filepath.Join(folder, filepath.Base(fake))); err != nil {
		t.Fatalf("link the fake PHP into %s: %v", folder, err)
	}

	m.activate(t, minor)

	return m
}

// scriptOf returns lines as a script that the fake PHP runs, one
// directive for each line.
func scriptOf(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

// writePharOf writes content as the composer.phar of m.
func writePharOf(t *testing.T, m machine, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(m.pharPath()), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(m.pharPath(), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// versionPhar returns the lines of a composer.phar that prints what
// composer --version --no-ansi prints for version.
func versionPhar(version string) []string {
	return []string{"stdout Composer version " + version + " 2026-12-10 12:00:00", "stdout PHP version 8.5.13 (cli)"}
}

// updateMachine returns a machine with an active PHP, and the fake
// getcomposer.org of composerMachine, which lists 2.2.34 and 2.11.4, and
// a composer.phar whose lines are those given: no composer.phar when none.
func updateMachine(t *testing.T, phar ...string) (machine, *composertest.Server) {
	t.Helper()

	m, server := composerMachine(t)
	m = withActivePHP(t, m, "8.5")

	if len(phar) > 0 {
		writePharOf(t, m, scriptOf(phar...))
	}

	return m, server
}

func TestComposerUpdate_PrintsWhatItDid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		phar    []string
		english string
		spanish string
		told    bool
	}{
		{
			name: "replaced_a_known_version", phar: versionPhar("2.10.0"), told: true,
			english: "Updated Composer from 2.10.0 to 2.11.4.",
			spanish: "Composer actualizado de 2.10.0 a 2.11.4.",
		},
		{
			name: "replaced_an_unknown_version", phar: []string{"a composer.phar that is no Composer"}, told: true,
			english: "Replaced composer.phar, whose version phpv could not read, with Composer 2.11.4.",
			spanish: "composer.phar sustituido por Composer 2.11.4, porque phpv no pudo leer su versión.",
		},
		{
			name: "up_to_date", phar: versionPhar("2.11.4"),
			english: "Composer 2.11.4 is up to date.",
			spanish: "Composer 2.11.4 está al día.",
		},
		{
			name: "a_preview_stays", phar: versionPhar("2.12.0-RC1"),
			english: "Composer 2.12.0-RC1 is up to date.",
			spanish: "Composer 2.12.0-RC1 está al día.",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			english, server := updateMachine(t, tc.phar...)
			spanishMachine, spanishServer := updateMachine(t, tc.phar...)

			told, toldSpanish := "", ""
			if tc.told {
				told = "Downloading " + server.URL + "/download/2.11.4/composer.phar.\n"
				toldSpanish = "Descargando " + spanishServer.URL + "/download/2.11.4/composer.phar.\n"
			}

			args := []string{"composer", "update"}
			assertOutput(t, args, english.run(args...), run{stdout: tc.english + "\n", stderr: told})
			assertOutput(t, args, spanishMachine.in("es").run(args...), run{stdout: tc.spanish + "\n", stderr: toldSpanish})
		})
	}
}

func TestComposerUpdate_ReplacesComposerPharOnlyWhenItGoesToANewerRelease(t *testing.T) {
	t.Parallel()

	newest := string(composertest.Release{Version: "2.11.4"}.Content())

	tests := []struct {
		name string
		from string
		want string
	}{
		{name: "an_older_version", from: "2.10.0", want: newest},
		{name: "the_newest", from: "2.11.4", want: ""},
		{name: "a_preview", from: "2.12.0-RC1", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, _ := updateMachine(t, versionPhar(tc.from)...)
			before := pharOf(t, m)

			if got := m.run("composer", "update"); got.code != 0 {
				t.Fatalf("phpv composer update = %+v, want exit 0", got)
			}

			want := tc.want
			if want == "" {
				want = before
			}

			if got := pharOf(t, m); got != want {
				t.Errorf("composer.phar after phpv composer update from %s = %q, want %q", tc.from, got, want)
			}
		})
	}
}

func TestComposerUpdate_PrintsItsDocument(t *testing.T) {
	t.Parallel()

	newest := composertest.Release{Version: "2.11.4"}

	tests := []struct {
		name    string
		content string
	}{
		{name: "updated", content: scriptOf(versionPhar("2.10.0")...)},
		{name: "updated_on_the_lts_line", content: scriptOf(versionPhar("2.2.30")...)},
		{name: "unknown_version_replaced", content: "a composer.phar that is no Composer\n"},

		// The file of the newest release, which the fake PHP cannot run:
		// only its SHA-256 shows that it is the target.
		{name: "unknown_version_that_is_the_target", content: string(newest.Content())},
		{name: "up_to_date", content: scriptOf(versionPhar("2.11.4")...)},
		{name: "preview_stays", content: scriptOf(versionPhar("2.12.0-RC1")...)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, _ := updateMachine(t)

			writePharOf(t, m, tc.content)

			got := m.run("composer", "update", "--json")
			if got.code != 0 || got.stderr != "" {
				t.Errorf("phpv composer update --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
			}

			assertGolden(t, m.withoutRoot(got.stdout))
		})
	}
}

func TestComposerUpdate_StopsWithoutComposerPhar(t *testing.T) {
	t.Parallel()

	m, server := updateMachine(t)

	args := []string{"composer", "update"}
	assertOutput(t, args, m.run(args...),
		failed(1, consoletest.ErrorBlock("Composer is not installed", "Install it with phpv composer install")))
	assertOutput(t, args, m.in("es").run(args...),
		failed(1, consoletest.ErrorBlock("Composer no está instalado", "Instálalo con phpv composer install")))
	assertJSON(t, m, args, 1, errorJSON("composer_not_installed", "Composer is not installed", "Install it with phpv composer install"))

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("the server got %v, want no request: there is nothing to update", requests)
	}

	if _, err := os.Lstat(filepath.Dir(m.pharPath())); err == nil {
		t.Errorf("the composer folder exists after phpv composer update with no composer.phar, want it missing")
	}
}

func TestComposerUpdate_ReportsEachFailureAndLeavesComposerPharAsItWas(t *testing.T) {
	t.Parallel()

	newest := composertest.Release{Version: "2.11.4"}

	tests := []struct {
		name    string
		prepare func(server *composertest.Server)
		path    string
		english consoletest.Template

		// announced reports that phpv said it downloads the file, as it
		// does before it asks for it.
		announced bool
	}{
		{
			name:    "list_breaks_the_rules",
			prepare: func(s *composertest.Server) { s.Serve("/versions", `{"stable":[]}`) },
			path:    "/versions",
			english: consoletest.Template{Message: "%s is not what getcomposer.org publishes for its releases", Hint: "Try again later, and if it fails again, check that no proxy changes the downloads"},
		},
		{
			name:    "list_download_fails",
			prepare: func(s *composertest.Server) { s.Fail("/versions", composertest.ServerError) },
			path:    "/versions",
			english: consoletest.Template{Message: "Could not download %s", Hint: "Check the internet connection, and the proxy in HTTPS_PROXY, then try again"},
		},
		{
			name:      "file_download_fails",
			prepare:   func(s *composertest.Server) { s.Fail(newest.URLPath(), composertest.ServerError) },
			path:      newest.URLPath(),
			announced: true,
			english:   consoletest.Template{Message: "Could not download %s", Hint: "Check the internet connection, and the proxy in HTTPS_PROXY, then try again"},
		},
		{
			name:      "file_does_not_match_its_checksum",
			prepare:   func(s *composertest.Server) { s.Fail(newest.URLPath(), composertest.WrongChecksum) },
			path:      newest.URLPath(),
			announced: true,
			english:   consoletest.Template{Message: "%s does not match its SHA-256 checksum", Hint: "Run the command again, and if it fails again, check that no proxy changes the downloads"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, server := updateMachine(t, versionPhar("2.10.0")...)
			tc.prepare(server)

			before := pharOf(t, m)
			url := server.URL + tc.path

			told := ""
			if tc.announced {
				told = "Downloading " + url + ".\n"
			}

			args := []string{"composer", "update"}
			assertOutput(t, args, m.run(args...), failed(1, told+tc.english.Fill(url)))

			if got := pharOf(t, m); got != before {
				t.Errorf("composer.phar after a failed phpv composer update = %q, want it as it was, %q", got, before)
			}

			entries, err := os.ReadDir(filepath.Dir(m.pharPath()))
			if err != nil || len(entries) != 1 {
				t.Errorf("the composer folder after a failed phpv composer update holds %v, %v, want composer.phar alone", entries, err)
			}
		})
	}
}

func TestComposerUpdate_RefusesABadUsageWithExitCode2(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		env     map[string]string
		args    []string
		message string
		hint    string
	}{
		{
			name: "argument_for_update", args: []string{"composer", "update", "2.2"},
			message: `The number of arguments of "phpv composer update" must be 0`, hint: "Run phpv composer update --help",
		},
		{
			name: "argument_for_update_in_spanish", env: spanish(), args: []string{"composer", "update", "2.2"},
			message: `El número de argumentos de "phpv composer update" debe ser 0`, hint: "Ejecuta phpv composer update --help",
		},
		{
			name: "unknown_flag", args: []string{"composer", "update", "--frobnicate"},
			message: `Unknown flag "--frobnicate"`, hint: "Run phpv composer update --help",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, server := updateMachine(t, versionPhar("2.10.0")...)
			for name, value := range tc.env {
				m = m.withEnv(name, value)
			}

			assertOutput(t, tc.args, m.run(tc.args...), failed(2, consoletest.ErrorBlock(tc.message, tc.hint)))
			assertJSON(t, m, tc.args, 2, errorJSON("usage", tc.message, tc.hint))

			if requests := server.Requests(); len(requests) != 0 {
				t.Errorf("phpv %v made the server get %v, want no request: a bad usage does no work", tc.args, requests)
			}
		})
	}
}
