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

	backup := filepath.Join(m.version("8.4"), "php.ini.phpv-bak")
	want := "movido a la capa de PHP 8.4: gd = true\n" +
		"movido a la capa de PHP 8.4: zip = false\n" +
		"movido a la capa de PHP 8.4: memory_limit = \"512M\"\n" +
		"fuera de la capa de PHP 8.4: C:\\php\\ext\\php_y.dll, una extensión dada por su ruta, y una capa nombra las extensiones\n" +
		"el php.ini anterior de PHP 8.4 se guardó como " + backup + "\n"

	args := []string{"ini", "import"}
	assertOutput(t, args, m.in("es").run(args...), printed(want))

	none := []string{"ini", "import"}
	assertOutput(t, none, m.in("es").run(none...), printed("Ningún php.ini tiene ediciones a mano, así que no hay nada que importar\n"))
}

func TestIniImport_ANamedVersionThatNobodyEditedWritesNothing(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	before := m.iniOf(t, "8.5")

	args := []string{"ini", "import", "--php", "8.5"}
	assertOutput(t, args, m.run(args...), printed("the php.ini of PHP 8.5 has no hand edits, so nothing was imported from it\n"))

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
		name string
		lang string
		want string
	}{
		{
			name: "english",
			want: "moved into the layer of PHP 8.5: display_errors = \"Off\"\n" +
				"left out of the layer of PHP 8.5: nothing, an extension whose DLL this version does not have\n" +
				"left out of the layer of PHP 8.5: opcache, an extension whose DLL this version does not have\n",
		},
		{
			name: "spanish",
			lang: "es",
			want: "movido a la capa de PHP 8.5: display_errors = \"Off\"\n" +
				"fuera de la capa de PHP 8.5: nothing, una extensión cuya DLL esta versión no tiene\n" +
				"fuera de la capa de PHP 8.5: opcache, una extensión cuya DLL esta versión no tiene\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := machineWithAnExtensionWithoutItsDLL(t)

			if tc.lang != "" {
				m = m.in(tc.lang)
			}

			got := m.run("ini", "import")
			backup := filepath.Join(m.version("8.5"), "php.ini.phpv-bak")

			if got.code != 0 || got.stderr != "" || !strings.HasPrefix(got.stdout, tc.want) || !strings.Contains(got.stdout, backup) {
				t.Errorf("phpv ini import = exit %d, stdout %q, stderr %q, want exit 0 and the lines %q, then the backup %s",
					got.code, got.stdout, got.stderr, tc.want, backup)
			}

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
