package app_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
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

	sync := []string{"sync"}
	assertShowsWithStderr(t, sync, m.run(sync...), run{},
		"PHP it asks for ^8.2", "Active PHP 8.4.16 MEETS", "Extensions it asks for 5, and PHP already includes 2",
		"INFO Turning on 1 extension in the global configuration.", "gd TURNED ON",
		"PHP 8.4 starts with the new php.ini DONE", "PHP 8.5 starts with the new php.ini DONE",
		"WARNING redis does not come in the PHP builds for Windows.",
		"DONE 1 extension turned on. The project only lacks redis.")

	for _, minor := range []string{"8.4", "8.5"} {
		if ini := m.iniOf(t, minor); !strings.Contains(ini, "\nextension=php_gd.dll\n") {
			t.Errorf("the php.ini of %s after phpv sync = %q, want gd on", minor, ini)
		}
	}

	assertShowsWithStderr(t, sync, m.in("es").run(sync...), run{},
		"PHP que pide ^8.2", "PHP activo 8.4.16 CUMPLE", "Extensiones que pide 5, y PHP ya integra 2",
		"AVISO redis no viene en las builds de PHP para Windows.",
		"INFO Nada que activar. Al proyecto solo le falta redis.")
}

func TestSync_WithPHPSyncsTheLayerOfThatVersion(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.writeProject(t, map[string]string{"composer.json": `{"require": {"ext-gd": "*", "ext-intl": "*"}}`})

	sync := []string{"sync", "--php", "8.4"}
	assertShowsWithStderr(t, sync, m.run(sync...), run{},
		"PHP 8.4 8.4.16", "INFO Turning on 1 extension only in the configuration of PHP 8.4.",
		"gd TURNED ON", "PHP starts with the new php.ini DONE", "DONE 1 extension turned on.")

	if ini := m.iniOf(t, "8.5"); strings.Contains(ini, "\nextension=php_gd.dll\n") {
		t.Errorf("the php.ini of 8.5 after phpv sync --php 8.4 = %q, want it as it was, with no gd", ini)
	}
}

func TestSync_DryRunSaysWhatWouldChangeAndWritesNothing(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.writeProject(t, laravelLike())

	before := m.iniOf(t, "8.4") + m.iniOf(t, "8.5")
	layer, err := os.ReadFile(filepath.Join(m.root, "config", "global.toml"))
	if err != nil {
		t.Fatal(err)
	}

	sync := []string{"sync", "--dry-run"}
	assertShowsWithStderr(t, sync, m.run(sync...), run{},
		"extension asked for by global on apply", "gd composer.json off turns on", "intl a/b on already active",
		"redis composer.json missing is in PECL", "INFO Nothing changed. phpv sync turns on gd.")

	if after := m.iniOf(t, "8.4") + m.iniOf(t, "8.5"); after != before {
		t.Errorf("the php.ini files after phpv sync --dry-run = %q, want them as they were: %q", after, before)
	}

	if after, err := os.ReadFile(filepath.Join(m.root, "config", "global.toml")); err != nil || string(after) != string(layer) {
		t.Errorf("the global layer after phpv sync --dry-run = %q, %v, want it as it was: %q", after, err, layer)
	}
}

func TestSync_ADryRunStopsAtAHandEditedPHPIniUnlessForced(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.writeProject(t, laravelLike())

	ini := filepath.Join(m.version("8.4"), "php.ini")
	if err := os.WriteFile(ini, []byte("; my own php.ini\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	before := m.iniOf(t, "8.4") + m.iniOf(t, "8.5")
	layer, err := os.ReadFile(filepath.Join(m.root, "config", "global.toml"))
	if err != nil {
		t.Fatal(err)
	}

	dryRun := []string{"sync", "--dry-run"}
	assertShowsWithStderr(t, dryRun, m.run(dryRun...),
		run{code: 1, stderr: consoletest.ErrorBlock("Someone edited the php.ini of PHP 8.4 by hand", "Keep the edits with phpv ini import, or run the command again with --force to overwrite them")},
		"Extensions it asks for 5, and PHP already includes 2")
	assertJSON(t, m, dryRun, 1, errorJSON("php_ini_edited", "Someone edited the php.ini of PHP 8.4 by hand",
		"Keep the edits with phpv ini import, or run the command again with --force to overwrite them"))

	forced := []string{"sync", "--dry-run", "--force"}
	assertShowsWithStderr(t, forced, m.run(forced...), run{},
		"gd composer.json off turns on", "intl a/b on does not load", "INFO Nothing changed. phpv sync turns on gd.")

	if after := m.iniOf(t, "8.4") + m.iniOf(t, "8.5"); after != before {
		t.Errorf("the php.ini files after phpv sync --dry-run = %q, want them as they were: %q", after, before)
	}

	if after, err := os.ReadFile(filepath.Join(m.root, "config", "global.toml")); err != nil || string(after) != string(layer) {
		t.Errorf("the global layer after phpv sync --dry-run = %q, %v, want it as it was: %q", after, err, layer)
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

func TestSync_ADryRunPrintsTheDocumentWithItsFlag(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.writeProject(t, laravelLike())

	got := m.run("sync", "--php", "8.5", "--dry-run", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv sync --php 8.5 --dry-run --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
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

// syncMachineThatCannotLoadGD returns a machine with 8.4 and 8.5 installed,
// whose PHP 8.4 cannot load gd though it has the DLL, and a project that
// requires gd and intl, which the global layer does not turn on yet.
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
		"INFO Turning on 2 extensions in the global configuration.", "gd DOES NOT LOAD", "intl TURNED ON",
		"PHP 8.4 starts with the new php.ini DONE", "PHP 8.5 starts with the new php.ini DONE",
		"ERROR PHP 8.4 cannot load gd.", "PHP says: Unable to load dynamic library 'php_gd.dll'")

	if ini := m.iniOf(t, "8.5"); strings.Contains(ini, "php_gd.dll") || !strings.Contains(ini, "\nextension=php_intl.dll\n") {
		t.Errorf("the php.ini of 8.5 after phpv sync = %q, want intl on and no gd", ini)
	}

	if ini := m.iniOf(t, "8.4"); strings.Contains(ini, "php_gd.dll") || !strings.Contains(ini, "\nextension=php_intl.dll\n") {
		t.Errorf("the php.ini of 8.4 after phpv sync = %q, want intl on and no gd", ini)
	}
}

func TestSync_SaysWhatPHPCannotLoadInSpanish(t *testing.T) {
	t.Parallel()

	m := syncMachineThatCannotLoadGD(t)

	sync := []string{"sync"}
	assertShowsWithStderr(t, sync, m.in("es").run(sync...), run{code: 1},
		"INFO Activando 2 extensiones en la configuración global.", "gd NO CARGA", "intl ACTIVADA",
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
		return map[string]any{"version": minor, "written": true, "skipped": []any{}, "error": nil}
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
		"layer":      "global",
		"changed":    []any{map[string]any{"kind": "extension", "name": "intl", "value": "on"}},
		"unchanged":  []any{},
		"versions":   []any{version("8.4"), version("8.5")},
		"notices":    []any{},
		"dry_run":    false,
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
			name:    "version_not_installed",
			machine: installed,
			args:    []string{"sync", "--php", "8.3"},
			want:    failed(1, consoletest.ErrorBlock("PHP 8.3 is not installed", "Install it with phpv install 8.3")),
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

func TestSync_IsTheSameUnderTheOldNameAndTheGroupExtDoesNotListIt(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.writeProject(t, laravelLike())

	dry := m.run("sync", "--dry-run")
	if old := m.run("ext", "sync", "--dry-run"); old != dry || old.code != 0 {
		t.Errorf("phpv ext sync --dry-run = %+v, want what phpv sync --dry-run prints: %+v", old, dry)
	}

	help := runPhpv(t, nil, "ext", "--help")
	if listed := regexp.MustCompile(`(?m)^\s{4}sync\s{2,}`).MatchString(help.stdout); listed {
		t.Errorf("phpv ext --help = %q, want its commands to leave the old name sync out", help.stdout)
	}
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
		{name: "a_dry_run", php: "^8.5", args: []string{"sync", "--dry-run", "--yes"}},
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
			choose, chooses := "Run phpv sync in a terminal to choose a PHP", tc.php == "^8.5" && tc.name != "a_document"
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
