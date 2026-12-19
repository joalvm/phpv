package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

func TestRun_RunsTheLauncherWhenTheExecutableIsNamedComposer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		program  string
		launcher bool
	}{
		{name: "composer_exe", program: "composer.exe", launcher: true},
		{name: "composer_in_any_case", program: "Composer.EXE", launcher: true},
		{name: "composer_without_extension", program: "composer", launcher: true},
		{name: "phpv_exe", program: "phpv.exe"},
		{name: "composer_in_the_name", program: "composer-setup.exe"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, _ := updateMachine(t, "stdout Composer ran", "args")
			got := m.startedAs(tc.program).run("--version")

			if tc.launcher {
				assertOutput(t, []string{"--version"}, got, printed("Composer ran\n--version\n"))

				return
			}

			if got.code != 0 || !strings.HasPrefix(got.stdout, "phpv ") {
				t.Errorf("phpv --version started as %s = %+v, want phpv's own version: only composer is the launcher", tc.program, got)
			}
		})
	}
}

func TestRun_RunsPhpvWhenTheExecutableIsUnknown(t *testing.T) {
	t.Parallel()

	m, _ := updateMachine(t, "stdout Composer ran")
	m.executable = ""

	if got := m.run("--version"); got.code != 0 || !strings.HasPrefix(got.stdout, "phpv ") {
		t.Errorf("phpv --version with no executable = %+v, want phpv's own version", got)
	}
}

func TestLauncher_PassesEveryArgumentToComposerAsTypedAndReadsNoneOfThem(t *testing.T) {
	t.Parallel()

	args := []string{
		"require", "vendor/package:^1.0", "a b", `say "hi"`, "^%PATH%!x!", "50%", "!",
		"--json", "--verbose", "--help", "-h", "--yes", "--no-color", "--version", "ext", "install", "",
	}

	m, server := updateMachine(t, "args", "exit 0")

	got := m.in("es").startedAs("composer.exe").run(args...)

	assertOutput(t, args, got, printed(strings.Join(args, "\n")+"\n"))

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("the launcher asked the server for %v, want no request: it downloads nothing", requests)
	}
}

func TestLauncher_PassesStdinAndEachStreamAndReturnsTheExitCodeOfComposer(t *testing.T) {
	t.Parallel()

	m, _ := updateMachine(t, "stdin", "stdout and what it printed", "stderr and a warning", "exit 3")
	typed := "an answer\n"
	m.typed = &typed

	assertOutput(t, nil, m.startedAs("composer.exe").run("install"),
		run{stdout: "an answer\nand what it printed\n", stderr: "and a warning\n", code: 3})
}

// TestLauncher_PassesTheEnvironmentOfPhpvToPHP does not call t.Parallel:
// it sets a variable of the process, which the launcher hands to PHP.
func TestLauncher_PassesTheEnvironmentOfPhpvToPHP(t *testing.T) {
	t.Setenv("PHPRC", `C:\Users\someone\php-rc`)

	m, _ := updateMachine(t, "env PHPRC")

	assertOutput(t, nil, m.startedAs("composer.exe").run(), printed("PHPRC=C:\\Users\\someone\\php-rc\n"))
}

// TestLauncher_ReportsEachErrorAsTextInTheLanguageOfTheUser does not call
// t.Parallel: its php_failed case starts a text file as php.exe, the one
// test of this package that does. A PHP that starts and fails gives an
// exit code and no error, so only a file that Windows cannot start
// reaches the error. Windows Server 2025 fails fast in kernel32 when
// three of these starts run at once, so no other test of the package
// starts one.
func TestLauncher_ReportsEachErrorAsTextInTheLanguageOfTheUser(t *testing.T) {
	m, _ := updateMachine(t)
	noPHP, _ := composerMachine(t)
	broken := brokenPHP(t, "8.5")
	brokenPath := filepath.Join(broken.current(), filepath.Base(phpexectest.Build(t)))

	tests := []struct {
		name    string
		machine machine
		english string
		spanish string
	}{
		{
			name: "no_active_version", machine: noPHP,
			english: consoletest.ErrorBlock("No PHP version is active", "Choose one with phpv use, like phpv use 8.5"),
			spanish: consoletest.ErrorBlock("Ninguna versión de PHP está activa", "Elige una con phpv use, como phpv use 8.5"),
		},
		{
			name: "composer_not_installed", machine: m,
			english: consoletest.ErrorBlock("Composer is not installed", "Install it with phpv install composer"),
			spanish: consoletest.ErrorBlock("Composer no está instalado", "Instálalo con phpv install composer"),
		},
		{
			name: "php_failed", machine: broken,
			english: consoletest.ErrorBlock(consoletest.Piece(brokenPath)+" did not start", "Run it by hand to see what it prints, or install that version again with phpv install"),
			spanish: consoletest.ErrorBlock(consoletest.Piece(brokenPath)+" no arrancó", "Ejecútalo a mano para ver qué imprime, o instala esa versión de nuevo con phpv install"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// --json is an argument for Composer: the launcher prints its
			// errors as text, and the exit code is 1.
			assertOutput(t, []string{"--json"}, tc.machine.startedAs("composer.exe").run("--json"), failed(1, tc.english))
			assertOutput(t, nil, tc.machine.in("es").startedAs("composer.exe").run(), failed(1, tc.spanish))
		})
	}
}

func TestLauncher_HandsOnWhatAPHPPrintsWhenItStartsAndFails(t *testing.T) {
	t.Parallel()

	const startup = "PHP Warning:  PHP Startup: Unable to load dynamic library 'php_gone.dll'"

	m, _ := updateMachine(t, "stdout Composer ran")
	phpexectest.Refuse(t, m.version("8.5"), 3, startup)

	assertOutput(t, nil, m.startedAs("composer.exe").run(), failed(3, startup+"\n"))
}

func TestLauncher_StopsWhenNoPhpvFolderIsKnown(t *testing.T) {
	t.Parallel()

	m, _ := updateMachine(t, "stdout Composer ran")
	m = m.withEnv("PHPV_HOME", "").startedAs("composer.exe")

	assertOutput(t, nil, m.run(), failed(1, consoletest.ErrorBlock("Neither PHPV_HOME nor LOCALAPPDATA is set", "Set PHPV_HOME to the folder where phpv keeps its PHP versions")))
}

// brokenPHP returns a machine whose active version, minor, has a PHP that
// is no program.
func brokenPHP(t *testing.T, minor string) machine {
	t.Helper()

	m, _ := composerMachine(t)
	folder := m.version(minor)

	if err := os.MkdirAll(folder, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(folder, filepath.Base(phpexectest.Build(t))), []byte("not a program"), 0o600); err != nil {
		t.Fatal(err)
	}

	m.activate(t, minor)
	writePharOf(t, m, "exit 0\n")

	return m
}
