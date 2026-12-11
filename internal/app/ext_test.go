package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// extBuild returns a fake build of PHP patch, like 8.5.13, that has gd and
// intl, which fakeBuild lacks, and a Zend extension for each of zends. With
// intl, no run skips an extension of the first global layer.
func extBuild(t *testing.T, patch string, zends ...string) phpbuildtest.Build {
	t.Helper()

	build := fakeBuild(t, patch, "")

	for _, name := range []string{"gd", "intl"} {
		file := "php_" + name + ".dll"
		build.Files["ext/"+file] = platformtest.PE{Exports: []string{"get_module"}}.Bytes(file)
	}

	for _, name := range zends {
		file := "php_" + name + ".dll"
		build.Files["ext/"+file] = platformtest.PE{Exports: []string{"zend_extension_entry"}}.Bytes(file)
	}

	return build
}

// extMachine returns a machine with PHP 8.4, which has a Zend opcache, and
// PHP 8.5, which does not, installed from fake builds through phpv
// install. Their php.ini comes from the first global layer.
func extMachine(t *testing.T) machine {
	t.Helper()

	m, _ := newMachine(t, nil).serve(t, extBuild(t, "8.4.16", "opcache"), extBuild(t, "8.5.13"))

	for _, minor := range []string{"8.4", "8.5"} {
		if got := m.run("install", minor); got.code != 0 {
			t.Fatalf("phpv install %s = %+v, want exit 0", minor, got)
		}
	}

	return m
}

// iniOf returns the php.ini of minor in the machine.
func (m machine) iniOf(t *testing.T, minor string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(m.version(minor), "php.ini"))
	if err != nil {
		t.Fatalf("read the php.ini of %s: %v", minor, err)
	}

	return string(data)
}

func TestExt_EnableTurnsAnExtensionOnInEveryVersion(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	enable := []string{"ext", "enable", "gd"}
	assertOutput(t, enable, m.run(enable...), printed("gd: on in the global layer\nphp.ini regenerated: 8.4, 8.5\n"))

	for _, minor := range []string{"8.4", "8.5"} {
		if ini := m.iniOf(t, minor); !strings.Contains(ini, "\nextension=gd\n") {
			t.Errorf("the php.ini of %s after phpv ext enable gd = %q, want gd on", minor, ini)
		}
	}

	again := m.in("es").run(enable...)
	assertOutput(t, enable, again, printed("gd: sin cambios en la capa global\n"))
}

func TestExt_DisableAndResetWorkOnTheLayerOfOneVersion(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	if got := m.run("ext", "enable", "gd"); got.code != 0 {
		t.Fatalf("phpv ext enable gd = %+v, want exit 0", got)
	}

	disable := []string{"ext", "disable", "gd", "--php", "8.5"}
	assertOutput(t, disable, m.run(disable...), printed("gd: off in the layer of PHP 8.5\nphp.ini regenerated: 8.5\n"))

	if ini := m.iniOf(t, "8.5"); strings.Contains(ini, "\nextension=gd\n") {
		t.Errorf("the php.ini of 8.5 with gd off in its layer = %q, want no gd", ini)
	}

	if ini := m.iniOf(t, "8.4"); !strings.Contains(ini, "\nextension=gd\n") {
		t.Errorf("the php.ini of 8.4 after gd went off in 8.5 alone = %q, want gd on", ini)
	}

	reset := []string{"ext", "reset", "gd", "--php", "8.5"}
	assertOutput(t, reset, m.in("es").run(reset...), printed("gd: vuelve a heredar en la capa de PHP 8.5\nphp.ini regenerado: 8.5\n"))

	if ini := m.iniOf(t, "8.5"); !strings.Contains(ini, "\nextension=gd\n") {
		t.Errorf("the php.ini of 8.5 after gd inherits again = %q, want gd on", ini)
	}
}

func TestExt_ASkippedExtensionGoesToStderrAndAZendOneLoadsAsZend(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	enable := []string{"ext", "enable", "opcache"}
	assertOutput(t, enable, m.run(enable...), run{
		stdout: "opcache: on in the global layer\nphp.ini regenerated: 8.4, 8.5\n",
		stderr: "PHP 8.5 skips opcache, which the global layer turns on: its build has no php_opcache.dll.\n",
	})

	if ini := m.iniOf(t, "8.4"); !strings.Contains(ini, "\nzend_extension=opcache\n") {
		t.Errorf("the php.ini of 8.4 after phpv ext enable opcache = %q, want zend_extension=opcache", ini)
	}
}

func TestExt_EnablePrintsTheWritingDocument(t *testing.T) {
	t.Parallel()

	got := extMachine(t).run("ext", "enable", "opcache", "gd", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ext enable opcache gd --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestExt_DisablePrintsTheNoticeOfAVersionWithoutTheDLLInTheDocument(t *testing.T) {
	t.Parallel()

	got := extMachine(t).run("ext", "disable", "opcache", "--php", "8.5", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ext disable opcache --php 8.5 --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestExt_ResetOfANameTheLayerLacksPrintsAnUnchangedDocument(t *testing.T) {
	t.Parallel()

	got := extMachine(t).run("ext", "reset", "gd", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ext reset gd --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestExt_WithNoVersionInstalledTheFirstGlobalLayerTakesTheChange(t *testing.T) {
	t.Parallel()

	m := newMachine(t, nil)

	enable := []string{"ext", "enable", "gd"}
	assertOutput(t, enable, m.run(enable...), printed("gd: on in the global layer\n"))

	layer, err := os.ReadFile(filepath.Join(m.root, "config", "global.toml"))
	if err != nil || !strings.Contains(string(layer), "curl = true") || !strings.Contains(string(layer), "gd = true") {
		t.Errorf("the global layer after phpv ext enable gd with no version installed = %q, %v, want the first global layer and gd", layer, err)
	}
}

func TestExt_EachErrorHasItsExitCodeAndText(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	tests := []struct {
		name string
		args []string
		want run
	}{
		{
			name: "no_name",
			args: []string{"ext", "enable"},
			want: failed(2, "phpv: the number of arguments of \"phpv ext enable\" must be at least 1. Run phpv ext enable --help.\n"),
		},
		{
			name: "unknown_flag",
			args: []string{"ext", "enable", "gd", "--nope"},
			want: failed(2, "phpv: unknown flag \"--nope\". Run phpv ext enable --help.\n"),
		},
		{
			name: "not_a_version",
			args: []string{"ext", "enable", "gd", "--php", "8"},
			want: failed(2, "phpv: \"8\" is not a minor version of PHP. Give a minor version, like 8.5.\n"),
		},
		{
			name: "empty_version",
			args: []string{"ext", "enable", "gd", "--php="},
			want: failed(2, "phpv: \"\" is not a minor version of PHP. Give a minor version, like 8.5.\n"),
		},
		{
			name: "invalid_name",
			args: []string{"ext", "enable", "g=d"},
			want: failed(2, "phpv: \"g=d\" is not a valid name. A name takes only letters, digits, _, . and -.\n"),
		},
		{
			name: "version_not_installed",
			args: []string{"ext", "reset", "gd", "--php", "8.3"},
			want: failed(1, "phpv: PHP 8.3 is not installed. Install it with phpv install 8.3.\n"),
		},
		{
			name: "unknown_extension",
			args: []string{"ext", "enable", "nosuch"},
			want: failed(1, "phpv: no installed version has php_nosuch.dll. See the extensions that each version has with phpv ext list.\n"),
		},
		{
			name: "dll_a_version_lacks",
			args: []string{"ext", "enable", "opcache", "--php", "8.5"},
			want: failed(1, "phpv: PHP 8.5 has no php_opcache.dll, so its layer cannot turn that extension on. "+
				"Choose a version that has php_opcache.dll, or run phpv ext reset opcache --php 8.5 to leave it out of that layer.\n"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertOutput(t, tc.args, m.run(tc.args...), tc.want)
		})
	}

	spanishArgs := []string{"ext", "enable", "g=d"}
	assertOutput(t, spanishArgs, m.in("es").run(spanishArgs...),
		failed(2, "phpv: \"g=d\" no es un nombre válido. Un nombre solo admite letras, dígitos, _, . y -.\n"))
}

func TestExt_AHandEditedPHPIniStopsTheCommandUntilForced(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	ini := filepath.Join(m.version("8.4"), "php.ini")
	if err := os.WriteFile(ini, []byte("; my own php.ini\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	enable := []string{"ext", "enable", "gd"}
	assertOutput(t, enable, m.run(enable...), failed(1, "phpv: someone edited the php.ini of PHP 8.4 by hand. "+
		"Keep the edits with phpv ini import, or run the command again with --force to overwrite them.\n"))
	assertJSON(t, m, enable, 1, errorJSON("php_ini_edited", "someone edited the php.ini of PHP 8.4 by hand",
		"Keep the edits with phpv ini import, or run the command again with --force to overwrite them"))

	forced := []string{"ext", "enable", "gd", "--force"}
	assertOutput(t, forced, m.run(forced...), printed("gd: on in the global layer\nphp.ini regenerated: 8.4, 8.5\n"))
}

func TestExt_ALayerThatPHPRefusesChangesNothing(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	layer := filepath.Join(m.root, "config", "global.toml")

	if err := os.WriteFile(layer, []byte("[settings]\n\"phpv_test.startup_error\" = \"broken on purpose\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	before := m.iniOf(t, "8.5")

	got := m.run("ext", "enable", "gd")
	if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "phpv: PHP 8.4 does not start with its new php.ini: ") ||
		!strings.Contains(got.stderr, "PHP Startup: broken on purpose") {
		t.Errorf("phpv ext enable gd with a layer that breaks startup = %+v, want exit 1 and PHP's line", got)
	}

	if after := m.iniOf(t, "8.5"); after != before {
		t.Errorf("the php.ini of 8.5 after a failed phpv ext enable gd = %q, want it as it was: %q", after, before)
	}
}

func TestExt_PrintsItsHelpInEnglish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, nil, "ext", "enable", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ext enable --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestExt_PrintsItsHelpInSpanish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, spanish(), "ext", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ext --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}
