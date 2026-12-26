package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

// handEditedMachine returns an extMachine whose php.ini of 8.4 has the
// edits of a user: gd on, zip off, memory_limit 512M, and an extension by
// its path, which no layer holds. It returns the text of that php.ini too.
func handEditedMachine(t *testing.T) (machine, string) {
	t.Helper()

	m := extMachine(t)

	text := m.iniOf(t, "8.4")
	text = strings.Replace(text, "extension=php_zip.dll\n", "extension=gd\n", 1)
	text = strings.Replace(text, "memory_limit = -1", "memory_limit = 512M", 1)
	text += "extension=C:\\php\\ext\\php_y.dll\n"

	if err := os.WriteFile(filepath.Join(m.version("8.4"), "php.ini"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	return m, text
}

func TestIniImport_PrintsItsDocument(t *testing.T) {
	t.Parallel()

	m, _ := handEditedMachine(t)

	got := m.run("ini", "import", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini import --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, m.withoutRoot(got.stdout))
}

func TestIniImport_PrintsItsDocumentWhenThereIsNothingToImport(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	got := m.run("ini", "import", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini import --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestIniImport_PrintsItsTextsInSpanish(t *testing.T) {
	t.Parallel()

	m, _ := handEditedMachine(t)

	backup := filepath.Join("versions", "8.4", "php.ini.phpv-bak")
	args := []string{"ini", "import"}
	assertShows(t, args, m.in("es").run(args...), 0,
		"INFO Buscando ediciones a mano en cada php.ini.", "PHP 8.4 gd, zip, memory_limit LISTO", "PHP 8.5 sin ediciones a mano OMITIDO",
		"AVISO Fuera de tus ajustes de PHP 8.4: C:\\php\\ext\\php_y.dll, una extensión dada por su ruta, y tus ajustes nombran las extensiones.",
		"LISTO 3 cambios pasaron a tus ajustes de PHP 8.4.", "El php.ini anterior se guardó como "+backup)

	assertShows(t, args, m.in("es").run(args...), 0, "LISTO Ningún php.ini tiene ediciones a mano, así que no hay nada que importar.")
}

func TestIniImport_ANamedVersionThatNobodyEditedWritesNothing(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	before := m.iniOf(t, "8.5")

	args := []string{"ini", "import", "--php", "8.5"}
	assertShows(t, args, m.run(args...), 0,
		"PHP 8.5 no hand edits SKIPPED", "DONE No php.ini has hand edits, so there is nothing to import.")

	if after := m.iniOf(t, "8.5"); after != before {
		t.Errorf("the php.ini of 8.5 after phpv ini import --php 8.5 = %q, want it as it was: %q", after, before)
	}

	if _, err := os.Stat(filepath.Join(m.version("8.5"), "php.ini.phpv-bak")); err == nil {
		t.Errorf("phpv ini import --php 8.5 wrote a backup of a php.ini that nobody edited")
	}
}

func TestIniImport_EachErrorHasItsExitCodeAndText(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	tests := []struct {
		name string
		args []string
		want run
	}{
		{
			name: "an_argument",
			args: []string{"ini", "import", "8.4"},
			want: failed(2, consoletest.ErrorBlock("The number of arguments of \"phpv ini import\" must be 0", "Run phpv ini import --help")),
		},
		{
			name: "no_force_flag",
			args: []string{"ini", "import", "--force"},
			want: failed(2, consoletest.ErrorBlock("Unknown flag \"--force\"", "Run phpv ini import --help")),
		},
		{
			name: "not_a_version",
			args: []string{"ini", "import", "--php", "8"},
			want: failed(2, consoletest.ErrorBlock("\"8\" is not a minor version of PHP", "Give a minor version, like 8.5")),
		},
		{
			name: "version_not_installed",
			args: []string{"ini", "import", "--php", "8.3"},
			want: failed(1, consoletest.ErrorBlock("PHP 8.3 is not installed", "Install it with phpv install 8.3")),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertOutput(t, tc.args, m.run(tc.args...), tc.want)
		})
	}
}

func TestIniImport_AHandEditThatBreaksPHPsStartupChangesNothing(t *testing.T) {
	t.Parallel()

	m, edited := handEditedMachine(t)

	path := filepath.Join(m.version("8.5"), "php.ini")
	text := m.iniOf(t, "8.5") + "phpv_test.startup_error = broken on purpose\n"

	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	layer := m.layerText(t, "")

	got := m.run("ini", "import")
	if got.code != 1 || got.stdout != "" || got.stderr != startupFailedImporting("8.5", path) {
		t.Errorf("phpv ini import = %+v, want exit 1 and PHP's line for 8.5", got)
	}

	if after := m.iniOf(t, "8.4"); after != edited {
		t.Errorf("the php.ini of 8.4 after a failed phpv ini import = %q, want the hand edit as it was: %q", after, edited)
	}

	for _, minor := range []string{"8.4", "8.5"} {
		if _, err := os.Stat(filepath.Join(m.version(minor), "php.ini.phpv-bak")); err == nil {
			t.Errorf("a failed phpv ini import left a backup in %s", minor)
		}
	}

	if after := m.layerText(t, ""); after != layer {
		t.Errorf("the global layer after a failed phpv ini import = %q, want it as it was: %q", after, layer)
	}
}

func TestIniImport_PrintsItsHelpInEnglish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, nil, "ini", "import", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini import --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestIniImport_PrintsItsHelpInSpanish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, spanish(), "ini", "import", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini import --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

// machineWithAnExtensionWithoutItsDLL returns an extMachine whose php.ini
// of 8.5, which has no php_opcache.dll, loads opcache and an extension
// that no version has, and sets display_errors.
func machineWithAnExtensionWithoutItsDLL(t *testing.T) machine {
	t.Helper()

	m := extMachine(t)

	text := m.iniOf(t, "8.5") + "zend_extension=opcache\nextension=nothing\ndisplay_errors = Off\n"
	if err := os.WriteFile(filepath.Join(m.version("8.5"), "php.ini"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	return m
}

func TestIniImport_LeavesOutAnExtensionWhoseDLLTheVersionLacks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		lang  string
		lines []string
	}{
		{
			name: "english",
			lines: []string{
				"PHP 8.5 display_errors DONE",
				"WARNING Left out of your settings for PHP 8.5: nothing, an extension whose DLL this version does not have.",
				"WARNING Left out of your settings for PHP 8.5: opcache, an extension whose DLL this version does not have.",
			},
		},
		{
			name: "spanish",
			lang: "es",
			lines: []string{
				"PHP 8.5 display_errors LISTO",
				"AVISO Fuera de tus ajustes de PHP 8.5: nothing, una extensión cuya DLL esta versión no tiene.",
				"AVISO Fuera de tus ajustes de PHP 8.5: opcache, una extensión cuya DLL esta versión no tiene.",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := machineWithAnExtensionWithoutItsDLL(t)

			if tc.lang != "" {
				m = m.in(tc.lang)
			}

			args := []string{"ini", "import"}
			backup := filepath.Join("versions", "8.5", "php.ini.phpv-bak")

			assertShowsWithStderr(t, args, m.run(args...), run{}, append(tc.lines, backup)...)

			if ini := m.iniOf(t, "8.5"); strings.Contains(ini, "opcache") || strings.Contains(ini, "nothing") || !strings.Contains(ini, "\ndisplay_errors = Off\n") {
				t.Errorf("the php.ini of 8.5 after phpv ini import = %q, want display_errors and no extension that has no DLL", ini)
			}
		})
	}
}

func TestIniImport_PrintsAnExtensionWithoutItsDLLInItsDocument(t *testing.T) {
	t.Parallel()

	m := machineWithAnExtensionWithoutItsDLL(t)

	got := m.run("ini", "import", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini import --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, m.withoutRoot(got.stdout))
}
