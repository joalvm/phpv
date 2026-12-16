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

	english, server := composerMachine(t)
	spanishMachine, _ := composerMachine(t)

	file := server.URL + "/download/2.11.4/composer.phar"
	phar := english.pharPath()

	assertOutput(t, []string{"composer", "install"}, english.run("composer", "install"),
		run{stdout: "Installed Composer 2.11.4 in " + phar + ".\n", stderr: "Downloading " + file + ".\n"})

	if content := pharOf(t, english); content != string(composertest.Release{Version: "2.11.4"}.Content()) {
		t.Errorf("composer.phar = %q, want the file of 2.11.4", content)
	}

	spanishFile := spanishMachine.composerURL + "/download/2.11.4/composer.phar"
	spanishPhar := spanishMachine.pharPath()

	assertOutput(t, []string{"composer", "install"}, spanishMachine.in("es").run("composer", "install"),
		run{stdout: "Composer 2.11.4 instalado en " + spanishPhar + ".\n", stderr: "Descargando " + spanishFile + ".\n"})
}

func TestComposerInstall_SaysThatComposerIsThereAndDownloadsNothing(t *testing.T) {
	t.Parallel()

	m, server := composerMachine(t)
	writePhar(t, m)

	phar := m.pharPath()

	assertOutput(t, []string{"composer", "install"}, m.run("composer", "install"),
		printed("Composer is already installed in "+phar+". Run phpv composer update to get its newest release.\n"))
	assertOutput(t, []string{"composer", "install"}, m.in("es").run("composer", "install"),
		printed("Composer ya está instalado en "+phar+". Ejecuta phpv composer update para obtener su última versión.\n"))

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

			got := m.run("composer", "install", "--json")
			if got.code != 0 || got.stderr != "" {
				t.Errorf("phpv composer install --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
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

		// announced is the file of the release being the URL that fails:
		// phpv said it downloads it before it did.
		announced bool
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
			name:      "file_download_fails",
			prepare:   func(s *composertest.Server) { s.Fail(release.URLPath(), composertest.ServerError) },
			path:      release.URLPath(),
			announced: true,
			english:   consoletest.Template{Message: "Could not download %s", Hint: "Check the internet connection, and the proxy in HTTPS_PROXY, then try again"},
			spanish:   consoletest.Template{Message: "No se pudo descargar %s", Hint: "Revisa la conexión a internet y el proxy de HTTPS_PROXY, y vuelve a intentarlo"},
		},
		{
			name:      "file_does_not_match_its_checksum",
			prepare:   func(s *composertest.Server) { s.Fail(release.URLPath(), composertest.WrongChecksum) },
			path:      release.URLPath(),
			announced: true,
			english:   consoletest.Template{Message: "%s does not match its SHA-256 checksum", Hint: "Run the command again, and if it fails again, check that no proxy changes the downloads"},
			spanish:   consoletest.Template{Message: "%s no coincide con su suma SHA-256", Hint: "Vuelve a ejecutar el comando y, si falla de nuevo, comprueba que ningún proxy modifique las descargas"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, server := composerMachine(t)
			tc.prepare(server)

			url := server.URL + tc.path
			args := []string{"composer", "install"}

			told, toldSpanish := "", ""
			if tc.announced {
				told, toldSpanish = "Downloading "+url+".\n", "Descargando "+url+".\n"
			}

			assertOutput(t, args, m.run(args...), failed(1, told+tc.english.Fill(url)))
			assertOutput(t, args, m.in("es").run(args...), failed(1, toldSpanish+tc.spanish.Fill(url)))

			if _, err := os.Lstat(m.pharPath()); err == nil {
				t.Errorf("composer.phar exists after a failed install, want it missing")
			}

			got := m.run("composer", "install", "--json")
			if got.code != 1 || got.stderr != "" {
				t.Errorf("phpv composer install --json = exit %d, stderr %q, want exit 1 and nothing on stderr", got.code, got.stderr)
			}

			assertGolden(t, strings.ReplaceAll(m.withoutRoot(got.stdout), server.URL, "<url>"))
		})
	}
}

func TestComposer_RefusesABadUsageWithExitCode2(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		env     map[string]string
		args    []string
		message string
		hint    string
	}{
		{
			name: "unknown_command_in_english", args: []string{"composer", "instal"},
			message: `Unknown command "instal" in "phpv composer"`, hint: "Run phpv composer --help",
		},
		{
			name: "unknown_command_in_spanish", env: spanish(), args: []string{"composer", "instal"},
			message: `Comando desconocido "instal" en "phpv composer"`, hint: "Ejecuta phpv composer --help",
		},
		{
			name: "argument_for_install", args: []string{"composer", "install", "2.11.4"},
			message: `The number of arguments of "phpv composer install" must be 0`, hint: "Run phpv composer install --help",
		},
		{
			name: "argument_for_install_in_spanish", env: spanish(), args: []string{"composer", "install", "2.11.4"},
			message: `El número de argumentos de "phpv composer install" debe ser 0`, hint: "Ejecuta phpv composer install --help",
		},
		{
			name: "unknown_flag", args: []string{"composer", "install", "--frobnicate"},
			message: `Unknown flag "--frobnicate"`, hint: "Run phpv composer install --help",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, server := composerMachine(t)
			for name, value := range tc.env {
				m = m.withEnv(name, value)
			}

			got := m.run(tc.args...)
			want := failed(2, consoletest.ErrorBlock(tc.message, tc.hint))
			assertOutput(t, tc.args, got, want)
			assertJSON(t, m, tc.args, 2, errorJSON("usage", tc.message, tc.hint))

			if requests := server.Requests(); len(requests) != 0 {
				t.Errorf("phpv %v made the server get %v, want no request: a bad usage does no work", tc.args, requests)
			}
		})
	}
}

func TestComposer_PrintsItsHelpWhenNoWordFollows(t *testing.T) {
	t.Parallel()

	alone := runPhpv(t, nil, "composer")
	asked := runPhpv(t, nil, "composer", "--help")

	if alone.code != 0 || alone.stderr != "" || alone.stdout == "" || alone != asked {
		t.Errorf("phpv composer = exit %d, stdout %q, stderr %q, want exit 0 and the help that phpv composer --help prints: %q",
			alone.code, alone.stdout, alone.stderr, asked.stdout)
	}
}

func TestComposer_PrintsItsHelpInEnglishAndSpanish(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
		args []string
	}{
		{name: "group_in_english", args: []string{"composer", "--help"}},
		{name: "group_in_spanish", env: spanish(), args: []string{"composer", "--help"}},
		{name: "install_in_english", args: []string{"composer", "install", "--help"}},
		{name: "install_in_spanish", env: spanish(), args: []string{"composer", "install", "--help"}},
		{name: "update_in_english", args: []string{"composer", "update", "--help"}},
		{name: "update_in_spanish", env: spanish(), args: []string{"composer", "update", "--help"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runPhpv(t, tc.env, tc.args...)
			if got.code != 0 || got.stderr != "" {
				t.Errorf("phpv %v = exit %d, stderr %q, want exit 0 and nothing on stderr", tc.args, got.code, got.stderr)
			}

			assertGolden(t, got.stdout)
		})
	}
}
