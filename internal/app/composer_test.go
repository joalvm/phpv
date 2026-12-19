package app_test

import (
	"os"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/console/consoletest"
)

// composerMachine returns a machine with no PHP whose Composer comes from
// a fake getcomposer.org that lists the LTS line, 2.2.34, and the newest
// release, 2.11.4.
func composerMachine(t *testing.T) (machine, *composertest.Server) {
	t.Helper()

	server := composertest.NewServer(t,
		composertest.Release{Version: "2.2.34", Path: "/lts/composer.phar"},
		composertest.Release{Version: "2.11.4"},
	)

	m := newMachine(t, nil)
	m.composerURL = server.URL

	return m, server
}

// pharOf returns the composer.phar of m, and fails when it is missing.
func pharOf(t *testing.T, m machine) string {
	t.Helper()

	data, err := os.ReadFile(m.pharPath())
	if err != nil {
		t.Fatalf("read composer.phar: %v", err)
	}

	return string(data)
}

// writePhar writes the composer.phar of a user into the phpv folder of m.
func writePhar(t *testing.T, m machine) {
	t.Helper()

	writePharOf(t, m, "a composer.phar of the user")
}

func TestComposerInstall_PrintsWhatItInstalled(t *testing.T) {
	t.Parallel()

	english, _ := composerMachine(t)
	spanish, _ := composerMachine(t)

	got := english.run("install", "composer")
	assertShows(t, []string{"install", "composer"}, got, 0, "INFO Installing Composer.", "Download composer.phar 2.11.4", "Check its SHA-256 checksum", "DONE Composer 2.11.4 installed: composer works now.")

	if got.stderr != "" {
		t.Errorf("phpv install composer printed %q on stderr, want nothing: its URL shows only with --verbose", got.stderr)
	}

	if content := pharOf(t, english); content != string(composertest.Release{Version: "2.11.4"}.Content()) {
		t.Errorf("composer.phar = %q, want the file of 2.11.4", content)
	}

	assertShows(t, []string{"install", "composer"}, spanish.in("es").run("install", "composer"), 0, "INFO Instalando Composer.", "Descargar composer.phar 2.11.4", "Comprobar su suma SHA-256", "LISTO Composer 2.11.4 instalado: composer ya funciona.")
}

func TestComposerInstall_SaysThatComposerIsThereAndDownloadsNothing(t *testing.T) {
	t.Parallel()

	m, server := composerMachine(t)
	writePhar(t, m)

	assertOutput(t, []string{"install", "composer"}, m.run("install", "composer"),
		printed(consoletest.Done("Composer is already installed.")+consoletest.Detail("Its newest release: phpv update")))
	assertOutput(t, []string{"install", "composer"}, m.in("es").run("install", "composer"),
		printed("\n  LISTO  Composer ya está instalado.\n\n  Su última versión: phpv update\n"))

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("the server got %v, want no request: composer.phar is there", requests)
	}

	if content := pharOf(t, m); content != "a composer.phar of the user" {
		t.Errorf("composer.phar = %q, want it as it was", content)
	}
}

func TestComposerInstall_PrintsItsDocument(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		present bool
	}{
		{name: "installed", present: false},
		{name: "already_installed", present: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, _ := composerMachine(t)
			if tc.present {
				writePhar(t, m)
			}

			got := m.run("install", "composer", "--json")
			if got.code != 0 || got.stderr != "" {
				t.Errorf("phpv install composer --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
			}

			assertGolden(t, m.withoutRoot(got.stdout))
		})
	}
}

func TestComposerInstall_ReportsEachFailureWithItsCodeAndTexts(t *testing.T) {
	t.Parallel()

	release := composertest.Release{Version: "2.11.4"}

	tests := []struct {
		name    string
		prepare func(server *composertest.Server)
		path    string
		english consoletest.Template
		spanish consoletest.Template

		// info is what the command prints before the error, by language: its
		// INFO, when the download of composer.phar began before the error.
		info map[string]string
	}{
		{
			name:    "list_breaks_the_rules",
			prepare: func(s *composertest.Server) { s.Serve("/versions", `{"stable":[]}`) },
			path:    "/versions",
			english: consoletest.Template{Message: "%s is not what getcomposer.org publishes for its releases", Hint: "Try again later, and if it fails again, check that no proxy changes the downloads"},
			spanish: consoletest.Template{Message: "%s no es lo que getcomposer.org publica para sus versiones", Hint: "Vuelve a intentarlo más tarde y, si falla de nuevo, comprueba que ningún proxy modifique las descargas"},
		},
		{
			name:    "checksum_breaks_the_rules",
			prepare: func(s *composertest.Server) { s.Serve(release.URLPath()+".sha256sum", "no sum\n") },
			path:    release.URLPath() + ".sha256sum",
			english: consoletest.Template{Message: "%s is not what getcomposer.org publishes for its releases", Hint: "Try again later, and if it fails again, check that no proxy changes the downloads"},
			spanish: consoletest.Template{Message: "%s no es lo que getcomposer.org publica para sus versiones", Hint: "Vuelve a intentarlo más tarde y, si falla de nuevo, comprueba que ningún proxy modifique las descargas"},
		},
		{
			name:    "list_download_fails",
			prepare: func(s *composertest.Server) { s.Fail("/versions", composertest.ServerError) },
			path:    "/versions",
			english: consoletest.Template{Message: "Could not download %s", Hint: "Check the internet connection, and the proxy in HTTPS_PROXY, then try again"},
			spanish: consoletest.Template{Message: "No se pudo descargar %s", Hint: "Revisa la conexión a internet y el proxy de HTTPS_PROXY, y vuelve a intentarlo"},
		},
		{
			name:    "file_download_fails",
			prepare: func(s *composertest.Server) { s.Fail(release.URLPath(), composertest.ServerError) },
			path:    release.URLPath(),
			info:    installingInfo(),
			english: consoletest.Template{Message: "Could not download %s", Hint: "Check the internet connection, and the proxy in HTTPS_PROXY, then try again"},
			spanish: consoletest.Template{Message: "No se pudo descargar %s", Hint: "Revisa la conexión a internet y el proxy de HTTPS_PROXY, y vuelve a intentarlo"},
		},
		{
			name:    "file_does_not_match_its_checksum",
			prepare: func(s *composertest.Server) { s.Fail(release.URLPath(), composertest.WrongChecksum) },
			path:    release.URLPath(),
			info:    installingInfo(),
			english: consoletest.Template{Message: "%s does not match its SHA-256 checksum", Hint: "Run the command again, and if it fails again, check that no proxy changes the downloads"},
			spanish: consoletest.Template{Message: "%s no coincide con su suma SHA-256", Hint: "Vuelve a ejecutar el comando y, si falla de nuevo, comprueba que ningún proxy modifique las descargas"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, server := composerMachine(t)
			tc.prepare(server)

			url := server.URL + tc.path
			args := []string{"install", "composer"}

			assertOutput(t, args, m.run(args...), failedAfter(tc.info["en"], 1, tc.english.Fill(url)))
			assertOutput(t, args, m.in("es").run(args...), failedAfter(tc.info["es"], 1, tc.spanish.Fill(url)))

			if _, err := os.Lstat(m.pharPath()); err == nil {
				t.Errorf("composer.phar exists after a failed install, want it missing")
			}

			got := m.run("install", "composer", "--json")
			if got.code != 1 || got.stderr != "" {
				t.Errorf("phpv install composer --json = exit %d, stderr %q, want exit 1 and nothing on stderr", got.code, got.stderr)
			}

			assertGolden(t, strings.ReplaceAll(m.withoutRoot(got.stdout), server.URL, "<url>"))
		})
	}
}

// failedAfter is a run that exits with code and stderr, after it printed
// stdout.
func failedAfter(stdout string, code int, stderr string) run {
	return run{stdout: stdout, stderr: stderr, code: code}
}

// installingInfo returns what phpv install composer prints, by language, before
// it downloads composer.phar. A scene that fails before that prints none.
func installingInfo() map[string]string {
	return map[string]string{
		"en": consoletest.Block("INFO", "Installing Composer."),
		"es": consoletest.Block("INFO", "Instalando Composer."),
	}
}

func TestComposer_TheGroupIsGone(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		env     map[string]string
		args    []string
		message string
		hint    string
	}{
		{
			name: "group_in_english", args: []string{"composer"},
			message: `phpv has no command "composer"`, hint: "Run phpv --help",
		},
		{
			name: "install_in_english", args: []string{"composer", "install"},
			message: `phpv has no command "composer"`, hint: "Run phpv --help",
		},
		{
			name: "install_in_spanish", env: spanish(), args: []string{"composer", "install"},
			message: `phpv no tiene el comando "composer"`, hint: "Ejecuta phpv --help",
		},
		{
			name: "update_in_english", args: []string{"composer", "update"},
			message: `phpv has no command "composer"`, hint: "Run phpv --help",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, server := composerMachine(t)
			for name, value := range tc.env {
				m = m.withEnv(name, value)
			}

			assertOutput(t, tc.args, m.run(tc.args...), failed(2, consoletest.ErrorBlock(tc.message, tc.hint)))
			assertJSON(t, m, tc.args, 2, errorJSON("usage", tc.message, tc.hint))

			if requests := server.Requests(); len(requests) != 0 {
				t.Errorf("phpv %v made the server get %v, want no request: an unknown command does no work", tc.args, requests)
			}
		})
	}
}

func TestComposerInstall_RefusesABadUsageWithExitCode2(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		env     map[string]string
		args    []string
		code    string
		message string
		hint    string
	}{
		{
			name: "another_case", args: []string{"install", "Composer"}, code: "version_invalid",
			message: `"Composer" is not a minor version of PHP`, hint: "Give a minor version, like 8.5",
		},
		{
			name: "another_case_in_spanish", env: spanish(), args: []string{"install", "Composer"}, code: "version_invalid",
			message: `"Composer" no es una versión menor de PHP`, hint: "Indica una versión menor, como 8.5",
		},
		{
			name: "composer_and_a_version", args: []string{"install", "composer", "8.5"}, code: "usage",
			message: `The number of arguments of "phpv install" must be 1`, hint: "Run phpv install --help",
		},
		{
			name: "unknown_flag", args: []string{"install", "composer", "--frobnicate"}, code: "usage",
			message: `Unknown flag "--frobnicate"`, hint: "Run phpv install --help",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, server := composerMachine(t)
			for name, value := range tc.env {
				m = m.withEnv(name, value)
			}

			assertOutput(t, tc.args, m.run(tc.args...), failed(2, consoletest.ErrorBlock(tc.message, tc.hint)))
			assertJSON(t, m, tc.args, 2, errorJSON(tc.code, tc.message, tc.hint))

			if requests := server.Requests(); len(requests) != 0 {
				t.Errorf("phpv %v made the server get %v, want no request: a bad usage does no work", tc.args, requests)
			}
		})
	}
}

func TestComposerInstall_PrintsItsHelpInEnglishAndSpanish(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
	}{
		{name: "english"},
		{name: "spanish", env: spanish()},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runPhpv(t, tc.env, "install", "--help")
			if got.code != 0 || got.stderr != "" || !strings.Contains(got.stdout, "install <version|composer>") {
				t.Errorf("phpv install --help = exit %d, stdout %q, stderr %q, want exit 0, the usage install <version|composer> and nothing on stderr", got.code, got.stdout, got.stderr)
			}

			assertGolden(t, got.stdout)
		})
	}
}
