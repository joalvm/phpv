package app_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// writeProject writes the files of a Composer project, by name, in the working
// folder of the machine.
func (m machine) writeProject(t *testing.T, files map[string]string) {
	t.Helper()

	for name, content := range files {
		if err := os.WriteFile(filepath.Join(m.project, name), []byte(content), 0o600); err != nil {
			t.Fatalf("write %s in the project: %v", name, err)
		}
	}
}

// laravelLike are the files of a project that asks for gd, which the builds
// have as a DLL, ctype and json, which PHP builds in, and redis, which no
// build has.
func laravelLike() map[string]string {
	return map[string]string{
		"composer.json": `{"name": "acme/app", "require": {"php": "^8.2", "ext-gd": "*", "ext-json": "*"}, "require-dev": {"ext-redis": "*"}}`,
		"composer.lock": `{"platform": {"ext-ctype": "*"}, "packages": [{"name": "a/b", "require": {"ext-intl": "*"}}]}`,
	}
}

func TestSync_TurnsOnWhatTheProjectRequiresAndSaysWhatNeedsPECL(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.writeProject(t, laravelLike())

	other := m.iniOf(t, "8.5")

	sync := []string{"sync"}
	assertShowsWithStderr(t, sync, m.run(sync...), run{},
		"PHP it asks for ^8.2", "Active PHP 8.4.16 MEETS", "Composer NONE", "Extensions it asks for 5, 2 missing",
		"INFO Turning on 1 extension in PHP 8.4.", "gd TURNED ON", "PHP starts with the new php.ini DONE",
		"WARNING redis does not come in the PHP builds for Windows.",
		"https://downloads.php.net/~windows/pecl/releases/redis/",
		"DONE 1 extension turned on. The project only lacks redis.")

	if ini := m.iniOf(t, "8.4"); !strings.Contains(ini, "\nextension=php_gd.dll\n") {
		t.Errorf("the php.ini of 8.4 after phpv sync = %q, want gd on", ini)
	}

	if got := m.iniOf(t, "8.5"); got != other {
		t.Errorf("the php.ini of 8.5 after phpv sync = %q, want it as it was: %q", got, other)
	}

	assertShowsWithStderr(t, sync, m.in("es").run(sync...), run{},
		"PHP que pide ^8.2", "PHP activo 8.4.16 CUMPLE", "Extensiones que pide 5, falta 1",
		"AVISO redis no viene en las builds de PHP para Windows.",
		"INFO Nada que activar. Al proyecto solo le falta redis.")
}

func TestSync_CheckSaysWhatPHPLacksAndWritesNothing(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.writeProject(t, laravelLike())
	before := m.settingsOf(t)

	check := []string{"sync", "--check"}
	assertShowsWithStderr(t, check, m.run(check...), run{code: 1},
		"extension in PHP 8.4 asked for by", "gd off composer.json", "redis missing composer.json",
		"intl active a/b", "ERROR The project lacks 2 extensions: gd and redis.")

	if diff := cmp.Diff(before, m.settingsOf(t)); diff != "" {
		t.Errorf("phpv sync --check changed the settings (-before +after):\n%s", diff)
	}
}

func TestSync_OnlyAHandEditedPHPIniOfTheActivePHPStopsIt(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.writeProject(t, laravelLike())

	edit := func(minor string) {
		t.Helper()

		ini := filepath.Join(m.version(minor), "php.ini")
		if err := os.WriteFile(ini, []byte("; my own php.ini\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	edit("8.4")
	edit("8.5")

	before := m.settingsOf(t)
	sync := []string{"sync"}
	stopped := consoletest.ErrorBlock("Someone edited the php.ini of PHP 8.4 by hand", "Keep the edits with phpv ini import, or run the command again with --force, which replaces the php.ini and keeps a copy of it")

	assertShowsWithStderr(t, sync, m.run(sync...), run{code: 1, stderr: stopped}, "Extensions it asks for 5, 3 missing")
	assertJSON(t, m, sync, 1, errorJSON("php_ini_edited", "Someone edited the php.ini of PHP 8.4 by hand",
		"Keep the edits with phpv ini import, or run the command again with --force, which replaces the php.ini and keeps a copy of it"))

	if diff := cmp.Diff(before, m.settingsOf(t)); diff != "" {
		t.Errorf("phpv sync changed the settings (-before +after):\n%s", diff)
	}

	m.succeed(t, "use", "8.5")
	m.succeed(t, "use", "8.4")

	forced := []string{"sync", "--force"}
	assertShowsWithStderr(t, forced, m.run(forced...), run{}, "gd TURNED ON")

	if got := m.iniOf(t, "8.5"); got != "; my own php.ini\n" {
		t.Errorf("the php.ini of 8.5 after phpv sync --force = %q, want it as it was", got)
	}
}

func TestSync_TheOptionsThatItNoLongerHasAreUnknown(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.writeProject(t, laravelLike())
	before := m.settingsOf(t)

	tests := []struct {
		args []string
		flag string
	}{
		{args: []string{"sync", "--dry-run"}, flag: "--dry-run"},
		{args: []string{"sync", "--php", "8.4"}, flag: "--php"},
		{args: []string{"sync", "--check", "--dry-run"}, flag: "--dry-run"},
		{args: []string{"sync", "--check", "--php", "8.4"}, flag: "--php"},
	}

	for _, tc := range tests {
		message := "Unknown flag \"" + tc.flag + "\""
		assertOutput(t, tc.args, m.run(tc.args...), failed(2, consoletest.ErrorBlock(message, "Run phpv sync --help")))
		assertJSON(t, m, tc.args, 2, errorJSON("usage", message, "Run phpv sync --help"))
	}

	if diff := cmp.Diff(before, m.settingsOf(t)); diff != "" {
		t.Errorf("phpv sync changed the settings (-before +after):\n%s", diff)
	}
}

func TestSync_ARequirementWithNothingToTurnOnSaysSo(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	m.writeProject(t, map[string]string{"composer.json": `{"require": {"ext-redis": "*"}}`})

	sync := []string{"sync"}
	assertShowsWithStderr(t, sync, m.run(sync...), run{},
		"WARNING redis does not come in the PHP builds for Windows.", "INFO Nothing to turn on. The project only lacks redis.")

	m.writeProject(t, map[string]string{"composer.json": `{"require": {"php": "^8.2"}}`})
	assertShowsWithStderr(t, sync, m.in("es").run(sync...), run{},
		"Extensiones que pide ninguna", "LISTO El proyecto tiene todo lo que pide.")
}

func TestSync_PrintsTheResultAsADocument(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.writeProject(t, laravelLike())

	got := m.run("sync", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv sync --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

// notLoadedLine is the line that the fake PHP prints for the extension gd
// whose DLL it cannot load, as the php.ini of phpv names it.
func notLoadedLine() string {
	missing := " (The specified module could not be found)"

	return "Warning: PHP Startup: Unable to load dynamic library 'php_gd.dll' (tried: " +
		filepath.Join("ext", "php_gd.dll") + missing + ", " + filepath.Join("ext", "php_php_gd.dll.dll") + missing +
		") in Unknown on line 0"
}

// syncMachineThatCannotLoadGD returns a machine whose active PHP 8.4 cannot
// load gd though it has the DLL, and a project that requires gd and intl,
// which the settings do not turn on yet.
func syncMachineThatCannotLoadGD(t *testing.T) machine {
	t.Helper()

	m := extMachine(t)
	m.succeed(t, "ext", "disable", "intl")
	phpexectest.CannotLoad(t, m.version("8.4"), "gd")
	m.writeProject(t, map[string]string{"composer.json": `{"name": "acme/app", "require": {"ext-gd": "*", "ext-intl": "*"}}`})

	return m
}

func TestSync_LeavesOutWhatPHPCannotLoadAndFailsAfterTurningOnTheRest(t *testing.T) {
	t.Parallel()

	m := syncMachineThatCannotLoadGD(t)

	sync := []string{"sync"}
	assertShowsWithStderr(t, sync, m.run(sync...), run{code: 1},
		"INFO Turning on 2 extensions in PHP 8.4.", "gd DOES NOT LOAD", "intl TURNED ON",
		"PHP starts with the new php.ini DONE",
		"ERROR PHP 8.4 cannot load gd.", "PHP says: Unable to load dynamic library 'php_gd.dll'")

	if ini := m.iniOf(t, "8.4"); strings.Contains(ini, "php_gd.dll") || !strings.Contains(ini, "\nextension=php_intl.dll\n") {
		t.Errorf("the php.ini of 8.4 after phpv sync = %q, want intl on and no gd", ini)
	}
}

func TestSync_SaysWhatPHPCannotLoadInSpanish(t *testing.T) {
	t.Parallel()

	m := syncMachineThatCannotLoadGD(t)

	sync := []string{"sync"}
	assertShowsWithStderr(t, sync, m.in("es").run(sync...), run{code: 1},
		"INFO Activando 2 extensiones en PHP 8.4.", "gd NO CARGA", "intl ACTIVADA",
		"ERROR PHP 8.4 no puede cargar gd.", "PHP dice: Unable to load dynamic library 'php_gd.dll'")
}

// requirementOf returns the entry of a requirement of any version of pkg in
// composer.json, judged without Composer.
func requirementOf(pkg string, met bool) map[string]any {
	return map[string]any{
		"package": pkg, "constraint": "*", "conflicts": false, "required_by": []any{"composer.json"},
		"version": "", "simulated": "", "hidden": false, "install": met, "run": met,
	}
}

func TestSync_PrintsWhatPHPCannotLoadAsADocumentAndFails(t *testing.T) {
	t.Parallel()

	m := syncMachineThatCannotLoadGD(t)

	version := func(minor string) any {
		return map[string]any{"version": minor, "written": true, "skipped": []any{}, "backup": nil, "error": nil}
	}

	pending := func(name string) any {
		return map[string]any{"name": name, "state": "pending", "required_by": []any{"composer.json"}}
	}

	want := map[string]any{
		"project":    "acme/app",
		"php":        map[string]any{"requires": "", "platform": "", "version": "8.4.16", "meets": nil, "refused_by": []any{}},
		"extensions": []any{pending("gd"), pending("intl")},
		"composer":   "",
		"requirements": []any{
			requirementOf("ext-gd", false), requirementOf("ext-intl", true),
		},
		"layer":      "8.4",
		"changed":    []any{map[string]any{"kind": "extension", "name": "intl", "value": "on"}},
		"unchanged":  []any{},
		"versions":   []any{version("8.4")},
		"notices":    []any{},
		"built_in":   []any{},
		"needs_pecl": []any{},
		"not_loaded": []any{map[string]any{"name": "gd", "version": "8.4", "reason": notLoadedLine()}},
	}

	assertJSON(t, m, []string{"sync"}, 1, want)
}

func TestSync_EachErrorHasItsExitCodeAndText(t *testing.T) {
	t.Parallel()

	empty := extMachine(t)

	notJSON := extMachine(t)
	notJSON.writeProject(t, map[string]string{"composer.lock": "{"})

	noVersion := newMachine(t, nil)
	noVersion.writeProject(t, laravelLike())

	installed := extMachine(t)
	installed.writeProject(t, laravelLike())

	tests := []struct {
		name    string
		machine machine
		args    []string
		want    run
	}{
		{
			name:    "no_project",
			machine: empty,
			args:    []string{"sync"},
			want:    failed(1, consoletest.ErrorBlock("There is no composer.json or composer.lock here.", "Go to the folder of your project and run phpv sync again")),
		},
		{
			name:    "invalid_json",
			machine: notJSON,
			args:    []string{"sync"},
			want:    failed(1, consoletest.ErrorBlock("composer.lock is not valid JSON", "Fix the file, or run composer validate to see what is wrong with it")),
		},
		{
			name:    "no_version_installed",
			machine: noVersion,
			args:    []string{"sync"},
			want:    failed(1, consoletest.ErrorBlock("No PHP version is installed", "Install one with phpv install, like phpv install 8.5")),
		},
		{
			name:    "an_argument",
			machine: empty,
			args:    []string{"sync", "gd"},
			want:    failed(2, consoletest.ErrorBlock("The number of arguments of \"phpv sync\" must be 0", "Run phpv sync --help")),
		},
		{
			name:    "unknown_flag",
			machine: empty,
			args:    []string{"sync", "--nope"},
			want:    failed(2, consoletest.ErrorBlock("Unknown flag \"--nope\"", "Run phpv sync --help")),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertOutput(t, tc.args, tc.machine.run(tc.args...), tc.want)
		})
	}

	assertJSON(t, notJSON, []string{"sync"}, 1, errorJSON("composer_json_invalid", "composer.lock is not valid JSON",
		"Fix the file, or run composer validate to see what is wrong with it"))
}

func TestSync_PrintsItsHelpInEnglish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, nil, "sync", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv sync --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestSync_PrintsItsHelpInSpanish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, spanish(), "sync", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv sync --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

// settingsOf returns the content of each settings file and php.ini of the
// machine, by path.
func (m machine) settingsOf(t *testing.T) map[string]string {
	t.Helper()

	found := map[string]string{}

	err := filepath.WalkDir(m.root, func(path string, entry fs.DirEntry, walked error) error {
		if walked != nil || entry.IsDir() || filepath.Ext(path) != ".toml" && entry.Name() != "php.ini" {
			return walked
		}

		content, err := os.ReadFile(path)
		found[path] = string(content)

		return err
	})
	if err != nil {
		t.Fatalf("read the settings of the machine: %v", err)
	}

	return found
}

func TestSync_SyncWritesNothingWithAPHPThatDoesNotMeet(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		php  string
		args []string
	}{
		{name: "without_a_terminal", php: "^8.5", args: []string{"sync"}},
		{name: "a_check", php: "^8.5", args: []string{"sync", "--check", "--yes"}},
		{name: "a_document", php: "^8.5", args: []string{"sync", "--json"}},
		{name: "yes_with_no_version_that_meets", php: "^9.0", args: []string{"sync", "--yes"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := extMachine(t)
			m.writeProject(t, map[string]string{"composer.json": `{"name": "acme/app", "require": {"php": "` + tc.php + `", "ext-gd": "*"}}`})
			before := m.settingsOf(t)

			got := m.run(tc.args...)
			said := consoletest.Collapsed(consoletest.Shown(got.stdout))

			if got.code != 1 || strings.Contains(said, "TURNED ON") {
				t.Errorf("phpv %v = exit %d, stdout %q, want exit 1 and nothing turned on", tc.args, got.code, got.stdout)
			}

			// With --json the document is the whole output, and with no version
			// that meets the project there is none to choose.
			choose, chooses := "Run phpv sync in a terminal to choose a PHP", tc.name == "without_a_terminal"
			if strings.Contains(said, choose) != chooses {
				t.Errorf("phpv %v showed %q, and it holds %q: %t, want %t", tc.args, said, choose, !chooses, chooses)
			}

			if tc.name == "a_document" {
				assertGolden(t, got.stdout)
			}

			if diff := cmp.Diff(before, m.settingsOf(t)); diff != "" {
				t.Errorf("phpv %v changed the settings (-before +after):\n%s", tc.args, diff)
			}
		})
	}
}
