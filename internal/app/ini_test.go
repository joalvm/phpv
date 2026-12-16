package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// layerText returns the text of the layer file of minor in the machine, or
// of the global layer when minor is "".
func (m machine) layerText(t *testing.T, minor string) string {
	t.Helper()

	name := "global.toml"
	if minor != "" {
		name = minor + ".toml"
	}

	data, err := os.ReadFile(filepath.Join(m.root, "config", name))
	if err != nil {
		t.Fatalf("read the layer %s: %v", name, err)
	}

	return string(data)
}

// withoutRoot returns text with the folder of the machine replaced by
// <root>, as it is spelled in text and in JSON, and with every separator of
// a path written as /, so a golden file holds no path of the machine that
// ran the test and reads the same on every system.
func (m machine) withoutRoot(text string) string {
	jsonRoot := strings.ReplaceAll(m.root, `\`, `\\`)
	text = strings.ReplaceAll(strings.ReplaceAll(text, jsonRoot, "<root>"), m.root, "<root>")

	return strings.ReplaceAll(strings.ReplaceAll(text, `\\`, "/"), `\`, "/")
}

// withEditor returns the machine whose EDITOR environment variable names
// the fake editor.
func (m machine) withEditor(fake platformtest.FakeEditor) machine {
	return m.withEnv("EDITOR", fake.Command())
}

func TestIni_SetChangesTheLayerAndRegeneratesEveryVersion(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	set := []string{"ini", "set", "memory_limit", "512M"}
	assertOutput(t, set, m.run(set...), printed("memory_limit: set to \"512M\" in the global layer\nphp.ini regenerated: 8.4, 8.5\n"))

	if layer := m.layerText(t, ""); !strings.Contains(layer, "memory_limit = \"512M\"") {
		t.Errorf("the global layer after phpv ini set memory_limit 512M = %q, want the directive", layer)
	}

	for _, minor := range []string{"8.4", "8.5"} {
		if ini := m.iniOf(t, minor); !strings.Contains(ini, "\nmemory_limit = 512M\n") {
			t.Errorf("the php.ini of %s after phpv ini set memory_limit 512M = %q, want memory_limit = 512M", minor, ini)
		}
	}

	again := m.in("es").run(set...)
	assertOutput(t, set, again, printed("memory_limit: sin cambios en la capa global\n"))
}

func TestIni_SetAndUnsetInTheLayerOfOneVersion(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	set := []string{"ini", "set", "memory_limit", "1G", "--php", "8.5"}
	assertOutput(t, set, m.in("es").run(set...), printed("memory_limit: valor \"1G\" en la capa de PHP 8.5\nphp.ini regenerado: 8.5\n"))

	if ini := m.iniOf(t, "8.5"); !strings.Contains(ini, "\nmemory_limit = 1G\n") {
		t.Errorf("the php.ini of 8.5 after the setting in its layer = %q, want memory_limit = 1G", ini)
	}

	if ini := m.iniOf(t, "8.4"); strings.Contains(ini, "memory_limit = 1G") {
		t.Errorf("the php.ini of 8.4 after a setting in the layer of 8.5 = %q, want it untouched", ini)
	}

	unset := []string{"ini", "unset", "memory_limit", "--php", "8.5"}
	assertOutput(t, unset, m.run(unset...), printed("memory_limit: inherits again in the layer of PHP 8.5\nphp.ini regenerated: 8.5\n"))

	if ini := m.iniOf(t, "8.5"); strings.Contains(ini, "memory_limit = 1G") {
		t.Errorf("the php.ini of 8.5 after unset = %q, want the global value back", ini)
	}

	assertOutput(t, unset, m.run(unset...), printed("memory_limit: unchanged in the layer of PHP 8.5\n"))
}

func TestIni_ASettingNoPHPKnowsIsWrittenWithANotice(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	set := []string{"ini", "set", "nosuch.directive", "1"}
	assertOutput(t, set, m.run(set...), run{
		stdout: "nosuch.directive: set to \"1\" in the global layer\nphp.ini regenerated: 8.4, 8.5\n",
		stderr: "No PHP that this change reaches knows nosuch.directive: phpv writes it all the same, " +
			"as an extension that is not on yet may add it.\n",
	})

	if layer := m.layerText(t, ""); !strings.Contains(layer, "\"nosuch.directive\" = \"1\"") {
		t.Errorf("the global layer after phpv ini set nosuch.directive 1 = %q, want the directive", layer)
	}
}

func TestIni_GetNamesTheLayerThatSetsTheValue(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	for _, args := range [][]string{
		{"ini", "set", "post_max_size", "30M", "--php", "8.5"},
		{"ini", "set", "nosuch.directive", "1"},
	} {
		m.succeed(t, args...)
	}

	tests := []struct {
		args []string
		want run
	}{
		{[]string{"ini", "get", "post_max_size", "--php", "8.5"}, printed("post_max_size = 30M (set by the layer of PHP 8.5)\n")},
		{[]string{"ini", "get", "memory_limit", "--php", "8.5"}, printed("memory_limit = -1 (set by the global layer)\n")},
		{[]string{"ini", "get", "post_max_size", "--php", "8.4"}, printed("post_max_size = 8M (set by the base php.ini of the build)\n")},
		{
			[]string{"ini", "get", "nosuch.directive", "--php", "8.4"},
			run{
				stdout: "nosuch.directive = 1 (set by the global layer)\n",
				stderr: "PHP 8.4 does not know nosuch.directive, which a layer sets: PHP does not use it until an extension that adds it is on.\n",
			},
		},
	}

	for _, tc := range tests {
		assertOutput(t, tc.args, m.run(tc.args...), tc.want)
	}

	m.activate(t, "8.4")

	active := []string{"ini", "get", "post_max_size"}
	assertOutput(t, active, m.in("es").run(active...), printed("post_max_size = 8M (fijada por la base php.ini de la compilación)\n"))
}

func TestIni_PathPrintsTheFilesOfTheActiveOrTheAskedVersion(t *testing.T) {
	t.Parallel()

	empty := newMachine(t, nil)
	global := filepath.Join(empty.root, "config", "global.toml")

	none := []string{"ini", "path"}
	assertOutput(t, none, empty.run(none...), printed("global layer: "+global+"\n"))

	m := extMachine(t)

	global = filepath.Join(m.root, "config", "global.toml")
	files := func(minor string) string {
		return "layer of PHP " + minor + ": " + filepath.Join(m.root, "config", minor+".toml") + "\n" +
			"php.ini of PHP " + minor + ": " + filepath.Join(m.root, "versions", minor, "php.ini") + "\n"
	}

	assertOutput(t, none, m.run(none...), printed("global layer: "+global+"\n"+files("8.4")))

	asked := []string{"ini", "path", "--php", "8.5"}
	assertOutput(t, asked, m.run(asked...), printed("global layer: "+global+"\n"+files("8.5")))

	spanish := m.in("es").run(none...)
	wantEs := "capa global: " + global + "\ncapa de PHP 8.4: " + filepath.Join(m.root, "config", "8.4.toml") +
		"\nphp.ini de PHP 8.4: " + filepath.Join(m.root, "versions", "8.4", "php.ini") + "\n"
	assertOutput(t, none, spanish, printed(wantEs))
}

func TestIni_EachCommandPrintsItsDocument(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		bare bool
	}{
		{name: "set", args: []string{"ini", "set", "memory_limit", "512M", "--json"}},
		{name: "set_unknown_to_every_php", args: []string{"ini", "set", "nosuch.directive", "1", "--php", "8.5", "--json"}},
		{name: "unset", args: []string{"ini", "unset", "memory_limit", "--json"}},
		{name: "unset_a_directive_the_layer_lacks", args: []string{"ini", "unset", "post_max_size", "--json"}},
		{name: "get", args: []string{"ini", "get", "memory_limit", "--php", "8.5", "--json"}},
		{name: "get_from_the_base", args: []string{"ini", "get", "post_max_size", "--php", "8.5", "--json"}},
		{name: "path", args: []string{"ini", "path", "--php", "8.4", "--json"}},
		{name: "path_with_no_version", args: []string{"ini", "path", "--json"}, bare: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, nil)
			if !tc.bare {
				m = extMachine(t)
			}

			got := m.run(tc.args...)
			if got.code != 0 || got.stderr != "" {
				t.Errorf("phpv %v = exit %d, stderr %q, want exit 0 and nothing on stderr", tc.args, got.code, got.stderr)
			}

			assertGolden(t, m.withoutRoot(got.stdout))
		})
	}
}

func TestIni_EachErrorHasItsExitCodeAndText(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	tests := []struct {
		name string
		args []string
		want run
	}{
		{
			name: "set_without_a_value",
			args: []string{"ini", "set", "memory_limit"},
			want: failed(2, consoletest.ErrorBlock("The number of arguments of \"phpv ini set\" must be 2", "Run phpv ini set --help")),
		},
		{
			name: "path_with_an_argument",
			args: []string{"ini", "path", "x"},
			want: failed(2, consoletest.ErrorBlock("The number of arguments of \"phpv ini path\" must be 0", "Run phpv ini path --help")),
		},
		{
			name: "unknown_flag",
			args: []string{"ini", "get", "memory_limit", "--nope"},
			want: failed(2, consoletest.ErrorBlock("Unknown flag \"--nope\"", "Run phpv ini get --help")),
		},
		{
			name: "not_a_version",
			args: []string{"ini", "get", "memory_limit", "--php", "8"},
			want: failed(2, consoletest.ErrorBlock("\"8\" is not a minor version of PHP", "Give a minor version, like 8.5")),
		},
		{
			name: "list_with_two_arguments",
			args: []string{"ini", "list", "a", "b"},
			want: failed(2, consoletest.ErrorBlock("The number of arguments of \"phpv ini list\" must be at most 1", "Run phpv ini list --help")),
		},
		{
			name: "list_of_a_version_that_is_not_a_version",
			args: []string{"ini", "list", "--php", "8"},
			want: failed(2, consoletest.ErrorBlock("\"8\" is not a minor version of PHP", "Give a minor version, like 8.5")),
		},
		{
			name: "list_of_a_version_that_is_not_installed",
			args: []string{"ini", "list", "--php", "8.3"},
			want: failed(1, consoletest.ErrorBlock("PHP 8.3 is not installed", "Install it with phpv install 8.3")),
		},
		{
			name: "invalid_name",
			args: []string{"ini", "set", "memory limit", "1"},
			want: failed(2, consoletest.ErrorBlock("\"memory limit\" is not a valid name", "A name takes only letters, digits, _, . and -")),
		},
		{
			name: "a_value_with_a_double_quote",
			args: []string{"ini", "set", "error_log", `a"b`},
			want: failed(2, consoletest.ErrorBlock("The value of error_log cannot be used: a value cannot hold a double quote", "Give the value on one line, without a double quote")),
		},
		{
			name: "extension_dir",
			args: []string{"ini", "set", "extension_dir", "x"},
			want: failed(1, consoletest.ErrorBlock("extension_dir is set by phpv itself, so no layer can change it", "Each version loads its extensions from the ext folder beside its php.exe")),
		},
		{
			name: "version_not_installed",
			args: []string{"ini", "unset", "memory_limit", "--php", "8.3"},
			want: failed(1, consoletest.ErrorBlock("PHP 8.3 is not installed", "Install it with phpv install 8.3")),
		},
		{
			name: "directive_unknown",
			args: []string{"ini", "get", "nosuch.directive", "--php", "8.5"},
			want: failed(1, consoletest.ErrorBlock("No layer sets nosuch.directive and PHP 8.5 does not know it", "Check the spelling, or turn on the extension that adds the directive")),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertOutput(t, tc.args, m.run(tc.args...), tc.want)
		})
	}

	noActive := []string{"ini", "get", "memory_limit"}
	assertOutput(t, noActive, newMachine(t, nil).run(noActive...),
		failed(1, consoletest.ErrorBlock("No PHP version is active", "Choose one with phpv use, like phpv use 8.5, or name a version with --php")))

	spanishArgs := []string{"ini", "set", "extension_dir", "x"}
	assertOutput(t, spanishArgs, m.in("es").run(spanishArgs...), failed(1, consoletest.ErrorBlock("phpv fija extension_dir por su cuenta, "+"así que ninguna capa puede cambiarla", "Cada versión carga sus extensiones de la carpeta ext junto a su php.exe")))
}

func TestIni_APHPThatDoesNotRunStopsTheCommandBeforeItWrites(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	before := m.layerText(t, "")

	phpexectest.Refuse(t, m.version("8.5"), 1, "PHP Warning:  PHP Startup: Unable to load dynamic library 'php_gone.dll'")

	set := []string{"ini", "set", "memory_limit", "512M"}
	want := failed(1, consoletest.ErrorBlock("PHP 8.5 did not run to read its modules and settings", "Run the php.exe of that version by hand to see what it prints, or install the version again"))
	assertOutput(t, set, m.run(set...), want)
	assertJSON(t, m, set, 1, errorJSON("php_failed", "PHP 8.5 did not run to read its modules and settings",
		"Run the php.exe of that version by hand to see what it prints, or install the version again"))

	list := []string{"ini", "list", "--changed"}
	assertOutput(t, list, m.run(list...), want)

	if after := m.layerText(t, ""); after != before {
		t.Errorf("the global layer after a command that stopped = %q, want it as it was: %q", after, before)
	}
}

func TestIni_ASettingThatBreaksPHPsStartupChangesNothing(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	layer := m.layerText(t, "")
	ini := m.iniOf(t, "8.5")

	got := m.run("ini", "set", "phpv_test.startup_error", "broken on purpose")
	if got.code != 1 || got.stdout != "" || got.stderr != startupFailed("8.4") {
		t.Errorf("phpv ini set phpv_test.startup_error = %+v, want exit 1 and PHP's line", got)
	}

	if after := m.layerText(t, ""); after != layer {
		t.Errorf("the global layer after a failed phpv ini set = %q, want it as it was: %q", after, layer)
	}

	if after := m.iniOf(t, "8.5"); after != ini {
		t.Errorf("the php.ini of 8.5 after a failed phpv ini set = %q, want it as it was: %q", after, ini)
	}
}

func TestIni_AHandEditedPHPIniStopsTheCommandUntilForced(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	if err := os.WriteFile(filepath.Join(m.version("8.4"), "php.ini"), []byte("; my own php.ini\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	set := []string{"ini", "set", "memory_limit", "512M"}
	assertOutput(t, set, m.run(set...), failed(1, consoletest.ErrorBlock("Someone edited the php.ini of PHP 8.4 by hand", "Keep the edits with phpv ini import, or run the command again with --force to overwrite them")))

	forced := append(set, "--force")
	assertOutput(t, forced, m.run(forced...), printed("memory_limit: set to \"512M\" in the global layer\nphp.ini regenerated: 8.4, 8.5\n"))
}

func TestIni_ImportMovesTheHandEditsIntoTheLayerAndSavesTheOldPHPIni(t *testing.T) {
	t.Parallel()

	m, edited := handEditedMachine(t)

	backup := filepath.Join(m.version("8.4"), "php.ini.phpv-bak")
	want := "moved into the layer of PHP 8.4: gd = true\n" +
		"moved into the layer of PHP 8.4: zip = false\n" +
		"moved into the layer of PHP 8.4: memory_limit = \"512M\"\n" +
		"left out of the layer of PHP 8.4: C:\\php\\ext\\php_y.dll, an extension given by its path, where a layer names extensions\n" +
		"the old php.ini of PHP 8.4 is saved as " + backup + "\n"

	args := []string{"ini", "import"}
	assertOutput(t, args, m.run(args...), printed(want))

	if got, err := os.ReadFile(backup); err != nil || string(got) != edited {
		t.Errorf("the php.ini.phpv-bak of 8.4 = %q, %v, want the php.ini as it was edited: %q", got, err, edited)
	}

	layer := m.layerText(t, "8.4")
	for _, line := range []string{"gd = true", "zip = false", "memory_limit = \"512M\""} {
		if !strings.Contains(layer, line) {
			t.Errorf("the layer of 8.4 after phpv ini import = %q, want %q", layer, line)
		}
	}

	ini := m.iniOf(t, "8.4")
	if !strings.Contains(ini, "\nextension=php_gd.dll\n") || strings.Contains(ini, "extension=php_zip.dll") || !strings.Contains(ini, "\nmemory_limit = 512M\n") {
		t.Errorf("the php.ini of 8.4 after phpv ini import = %q, want gd on, zip off and memory_limit = 512M", ini)
	}

	if _, err := os.Stat(filepath.Join(m.version("8.5"), "php.ini.phpv-bak")); err == nil {
		t.Errorf("the php.ini of 8.5 has a backup, but it had no hand edit")
	}

	set := []string{"ini", "set", "memory_limit", "1G"}
	if got := m.run(set...); got.code != 0 {
		t.Errorf("phpv ini set after phpv ini import = %+v, want exit 0: the hand edit no longer blocks", got)
	}
}

func TestIni_PrintsItsHelpInEnglish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, nil, "ini", "set", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini set --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestIni_PrintsItsHelpInSpanish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, spanish(), "ini", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestIni_ListWithNoVersionInstalledPrintsTheHeaderAndAnEmptyDocument(t *testing.T) {
	t.Parallel()

	m := newMachine(t, nil)

	list := []string{"ini", "list"}
	assertOutput(t, list, m.run(list...), printed("directive  global\n"))
	assertOutput(t, list, m.in("es").run(list...), printed("directiva  global\n"))
	assertJSON(t, m, list, 0, map[string]any{"versions": []any{}, "effective_version": nil, "settings": []any{}})
}

func TestIni_ListNamesTheEffectiveVersionOfItsDocument(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	m.succeed(t, "ini", "set", "memory_limit", "1G", "--php", "8.5")

	// The first global layer sets memory_limit to -1, and 8.4 is the active
	// version.
	assertJSON(t, m, []string{"ini", "list", "memory_limit"}, 0, map[string]any{
		"versions":          []any{"8.4", "8.5"},
		"effective_version": "8.4",
		"settings": []any{map[string]any{
			"directive": "memory_limit", "global": "-1", "layers": map[string]any{"8.4": nil, "8.5": "1G"}, "effective": "-1",
		}},
	})

	assertJSON(t, m, []string{"ini", "list", "memory_limit", "--php", "8.5"}, 0, map[string]any{
		"versions":          []any{"8.5"},
		"effective_version": "8.5",
		"settings": []any{map[string]any{
			"directive": "memory_limit", "global": "-1", "layers": map[string]any{"8.5": "1G"}, "effective": "1G",
		}},
	})
}
