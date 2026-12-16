package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
		"composer.json": `{"require": {"php": "^8.2", "ext-gd": "*", "ext-json": "*"}, "require-dev": {"ext-redis": "*"}}`,
		"composer.lock": `{"platform": {"ext-ctype": "*"}, "packages": [{"name": "a/b", "require": {"ext-intl": "*"}}]}`,
	}
}

func TestExtSync_TurnsOnWhatTheProjectRequiresAndSaysWhatNeedsPECL(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.writeProject(t, laravelLike())

	sync := []string{"ext", "sync"}
	assertOutput(t, sync, m.run(sync...), run{
		stdout: "gd: on in the global layer\n" +
			"intl: unchanged in the global layer\n" +
			"php.ini regenerated: 8.4, 8.5\n" +
			"built in, no DLL needed: ctype, json\n",
		stderr: "redis is not in the build of PHP 8.4, 8.5: it needs PECL, which phpv does not install yet\n",
	})

	for _, minor := range []string{"8.4", "8.5"} {
		if ini := m.iniOf(t, minor); !strings.Contains(ini, "\nextension=php_gd.dll\n") {
			t.Errorf("the php.ini of %s after phpv ext sync = %q, want gd on", minor, ini)
		}
	}

	again := m.in("es").run(sync...)
	assertOutput(t, sync, again, run{
		stdout: "gd: sin cambios en la capa global\n" +
			"intl: sin cambios en la capa global\n" +
			"integradas, sin DLL: ctype, json\n",
		stderr: "redis no está en la compilación de PHP 8.4, 8.5: necesita PECL, que phpv aún no instala\n",
	})
}

func TestExtSync_WithPHPSyncsTheLayerOfThatVersion(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.writeProject(t, map[string]string{"composer.json": `{"require": {"ext-gd": "*", "ext-intl": "*"}}`})

	sync := []string{"ext", "sync", "--php", "8.4"}
	assertOutput(t, sync, m.run(sync...), printed("gd: on in the layer of PHP 8.4\nintl: on in the layer of PHP 8.4\nphp.ini regenerated: 8.4\n"))

	if ini := m.iniOf(t, "8.5"); strings.Contains(ini, "\nextension=php_gd.dll\n") {
		t.Errorf("the php.ini of 8.5 after phpv ext sync --php 8.4 = %q, want it as it was, with no gd", ini)
	}
}

func TestExtSync_DryRunSaysWhatWouldChangeAndWritesNothing(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.writeProject(t, laravelLike())

	before := m.iniOf(t, "8.4") + m.iniOf(t, "8.5")
	layer, err := os.ReadFile(filepath.Join(m.root, "config", "global.toml"))
	if err != nil {
		t.Fatal(err)
	}

	sync := []string{"ext", "sync", "--dry-run"}
	assertOutput(t, sync, m.run(sync...), run{
		stdout: "gd: on in the global layer\n" +
			"intl: unchanged in the global layer\n" +
			"built in, no DLL needed: ctype, json\n" +
			"Dry run: nothing was written\n",
		stderr: "redis is not in the build of PHP 8.4, 8.5: it needs PECL, which phpv does not install yet\n",
	})

	if after := m.iniOf(t, "8.4") + m.iniOf(t, "8.5"); after != before {
		t.Errorf("the php.ini files after phpv ext sync --dry-run = %q, want them as they were: %q", after, before)
	}

	if after, err := os.ReadFile(filepath.Join(m.root, "config", "global.toml")); err != nil || string(after) != string(layer) {
		t.Errorf("the global layer after phpv ext sync --dry-run = %q, %v, want it as it was: %q", after, err, layer)
	}
}

func TestExtSync_ADryRunStopsAtAHandEditedPHPIniUnlessForced(t *testing.T) {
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

	dryRun := []string{"ext", "sync", "--dry-run"}
	assertOutput(t, dryRun, m.run(dryRun...), failed(1, consoletest.ErrorBlock("Someone edited the php.ini of PHP 8.4 by hand", "Keep the edits with phpv ini import, or run the command again with --force to overwrite them")))
	assertJSON(t, m, dryRun, 1, errorJSON("php_ini_edited", "Someone edited the php.ini of PHP 8.4 by hand",
		"Keep the edits with phpv ini import, or run the command again with --force to overwrite them"))

	forced := []string{"ext", "sync", "--dry-run", "--force"}
	assertOutput(t, forced, m.run(forced...), run{
		stdout: "gd: on in the global layer\n" +
			"intl: unchanged in the global layer\n" +
			"built in, no DLL needed: ctype, json\n" +
			"Dry run: nothing was written\n",
		stderr: "redis is not in the build of PHP 8.4, 8.5: it needs PECL, which phpv does not install yet\n",
	})

	if after := m.iniOf(t, "8.4") + m.iniOf(t, "8.5"); after != before {
		t.Errorf("the php.ini files after phpv ext sync --dry-run = %q, want them as they were: %q", after, before)
	}

	if after, err := os.ReadFile(filepath.Join(m.root, "config", "global.toml")); err != nil || string(after) != string(layer) {
		t.Errorf("the global layer after phpv ext sync --dry-run = %q, %v, want it as it was: %q", after, err, layer)
	}
}

func TestExtSync_ARequirementWithNothingToTurnOnSaysSo(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	m.writeProject(t, map[string]string{"composer.json": `{"require": {"ext-redis": "*"}}`})

	sync := []string{"ext", "sync"}
	assertOutput(t, sync, m.run(sync...), run{
		stdout: "No extension to turn on\n",
		stderr: "redis is not in the build of PHP 8.4, 8.5: it needs PECL, which phpv does not install yet\n",
	})

	m.writeProject(t, map[string]string{"composer.json": `{"require": {"php": "^8.2"}}`})
	assertOutput(t, sync, m.in("es").run(sync...), printed("El proyecto no pide ninguna extensión\n"))
}

func TestExtSync_PrintsTheResultAsADocument(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.writeProject(t, laravelLike())

	got := m.run("ext", "sync", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ext sync --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestExtSync_ADryRunPrintsTheDocumentWithItsFlag(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.writeProject(t, laravelLike())

	got := m.run("ext", "sync", "--php", "8.5", "--dry-run", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ext sync --php 8.5 --dry-run --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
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
	m.writeProject(t, map[string]string{"composer.json": `{"require": {"ext-gd": "*", "ext-intl": "*"}}`})

	return m
}

func TestExtSync_LeavesOutWhatPHPCannotLoadAndFailsAfterTurningOnTheRest(t *testing.T) {
	t.Parallel()

	m := syncMachineThatCannotLoadGD(t)

	sync := []string{"ext", "sync"}
	assertOutput(t, sync, m.run(sync...), run{
		stdout: "intl: on in the global layer\nphp.ini regenerated: 8.4, 8.5\n",
		stderr: "gd does not load in PHP 8.4, so phpv left it out: " + notLoadedLine() + "\n",
		code:   1,
	})

	if ini := m.iniOf(t, "8.5"); strings.Contains(ini, "php_gd.dll") || !strings.Contains(ini, "\nextension=php_intl.dll\n") {
		t.Errorf("the php.ini of 8.5 after phpv ext sync = %q, want intl on and no gd", ini)
	}

	if ini := m.iniOf(t, "8.4"); strings.Contains(ini, "php_gd.dll") || !strings.Contains(ini, "\nextension=php_intl.dll\n") {
		t.Errorf("the php.ini of 8.4 after phpv ext sync = %q, want intl on and no gd", ini)
	}
}

func TestExtSync_SaysWhatPHPCannotLoadInSpanish(t *testing.T) {
	t.Parallel()

	m := syncMachineThatCannotLoadGD(t)

	sync := []string{"ext", "sync"}
	assertOutput(t, sync, m.in("es").run(sync...), run{
		stdout: "intl: activada en la capa global\nphp.ini regenerado: 8.4, 8.5\n",
		stderr: "gd no carga en PHP 8.4, así que phpv la dejó fuera: " + notLoadedLine() + "\n",
		code:   1,
	})
}

func TestExtSync_PrintsWhatPHPCannotLoadAsADocumentAndFails(t *testing.T) {
	t.Parallel()

	m := syncMachineThatCannotLoadGD(t)

	version := func(minor string) any {
		return map[string]any{"version": minor, "written": true, "skipped": []any{}}
	}

	want := map[string]any{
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

	assertJSON(t, m, []string{"ext", "sync"}, 1, want)
}

func TestExtSync_EachErrorHasItsExitCodeAndText(t *testing.T) {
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
			args:    []string{"ext", "sync"},
			want:    failed(1, consoletest.ErrorBlock("No composer.json or composer.lock in "+empty.project, "Run the command in the folder of a PHP project")),
		},
		{
			name:    "invalid_json",
			machine: notJSON,
			args:    []string{"ext", "sync"},
			want:    failed(1, consoletest.ErrorBlock("composer.lock is not valid JSON", "Fix the file, or run composer validate to see what is wrong with it")),
		},
		{
			name:    "no_version_installed",
			machine: noVersion,
			args:    []string{"ext", "sync"},
			want:    failed(1, consoletest.ErrorBlock("No PHP version is installed", "Install one with phpv install, like phpv install 8.5")),
		},
		{
			name:    "version_not_installed",
			machine: installed,
			args:    []string{"ext", "sync", "--php", "8.3"},
			want:    failed(1, consoletest.ErrorBlock("PHP 8.3 is not installed", "Install it with phpv install 8.3")),
		},
		{
			name:    "an_argument",
			machine: empty,
			args:    []string{"ext", "sync", "gd"},
			want:    failed(2, consoletest.ErrorBlock("The number of arguments of \"phpv ext sync\" must be 0", "Run phpv ext sync --help")),
		},
		{
			name:    "unknown_flag",
			machine: empty,
			args:    []string{"ext", "sync", "--nope"},
			want:    failed(2, consoletest.ErrorBlock("Unknown flag \"--nope\"", "Run phpv ext sync --help")),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertOutput(t, tc.args, tc.machine.run(tc.args...), tc.want)
		})
	}

	assertJSON(t, notJSON, []string{"ext", "sync"}, 1, errorJSON("composer_json_invalid", "composer.lock is not valid JSON",
		"Fix the file, or run composer validate to see what is wrong with it"))
}

func TestExtSync_PrintsItsHelpInEnglish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, nil, "ext", "sync", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ext sync --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestExtSync_PrintsItsHelpInSpanish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, spanish(), "ext", "sync", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ext sync --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}
