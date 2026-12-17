package phpexec

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// writeIni writes lines into a new php.ini and returns its path.
func writeIni(t *testing.T, lines ...string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "php.ini")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	return path
}

// extDir returns a new extension folder that holds a file for each name,
// like php_curl.dll.
func extDir(t *testing.T, names ...string) string {
	t.Helper()

	dir := t.TempDir()

	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("a fake DLL"), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	return dir
}

// builtins returns the modules of PHP 8.5.13 without php.ini, as Modules
// sorts them.
func builtins() []string {
	return []string{
		"Core", "PDO", "Phar", "Reflection", "SPL", "SimpleXML", "Zend OPcache", "bcmath", "calendar",
		"ctype", "date", "dom", "filter", "hash", "iconv", "json", "lexbor", "libxml", "mysqlnd", "pcre",
		"random", "readline", "session", "standard", "tokenizer", "uri", "xml", "xmlreader", "xmlwriter", "zlib",
	}
}

// missingDLL returns PHP's startup line for the extension gd, whose DLL
// is missing from dir.
func missingDLL(dir string) string {
	sep := string(os.PathSeparator)

	return "Warning: PHP Startup: Unable to load dynamic library 'gd' (tried: " +
		dir + sep + "gd (The specified module could not be found), " +
		dir + sep + "php_gd.dll (The specified module could not be found)) in Unknown on line 0"
}

func TestPHP_ModulesWithoutIniAreTheBuiltIns(t *testing.T) {
	t.Parallel()

	got, err := New(phpexectest.Build(t)).Modules(t.Context(), "")
	if err != nil {
		t.Fatalf("Modules without php.ini: %v", err)
	}

	if diff := cmp.Diff(builtins(), got); diff != "" {
		t.Errorf("Modules without php.ini (-want +got):\n%s", diff)
	}
}

func TestPHP_ModulesListAnExtensionWhoseDLLIsThere(t *testing.T) {
	t.Parallel()

	ini := writeIni(t, "extension_dir = "+extDir(t, "php_curl.dll"), "extension=curl")

	got, err := New(phpexectest.Build(t)).Modules(t.Context(), ini)
	if err != nil {
		t.Fatalf("Modules with %s: %v", ini, err)
	}

	want := slices.Insert(builtins(), slices.Index(builtins(), "date"), "curl")
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Modules with curl on (-want +got):\n%s", diff)
	}
}

func TestPHP_ModulesListAZendExtensionOnce(t *testing.T) {
	t.Parallel()

	ini := writeIni(t, "extension_dir = "+extDir(t, "php_xdebug.dll"), "zend_extension=xdebug")

	got, err := New(phpexectest.Build(t)).Modules(t.Context(), ini)
	if err != nil {
		t.Fatalf("Modules with %s: %v", ini, err)
	}

	if count := strings.Count(strings.Join(got, "\n")+"\n", "\nxdebug\n"); count != 1 {
		t.Errorf("Modules with xdebug on = %q, want xdebug once, though PHP lists it in both sections", got)
	}
}

func TestPHP_SettingsAreThoseOfTheIniWithoutDisplayFlags(t *testing.T) {
	t.Parallel()

	ini := writeIni(t, "memory_limit = 256M", `date.timezone = "Europe/Madrid"`)

	got, err := New(phpexectest.Build(t)).Settings(t.Context(), ini)
	if err != nil {
		t.Fatalf("Settings with %s: %v", ini, err)
	}

	want := map[string]string{
		"memory_limit":           "256M",
		"date.timezone":          "Europe/Madrid",
		"error_log":              "",
		"display_errors":         "1",
		"display_startup_errors": "1",
		"log_errors":             "0",
	}

	for name, value := range want {
		if got[name] != value {
			t.Errorf("Settings with %s: %s = %q, want %q", ini, name, got[name], value)
		}
	}
}

func TestPHP_SettingsReadAHardenedIniAndOneInTheANSICodePage(t *testing.T) {
	t.Parallel()

	const disabled = "ini_get_all,json_encode,parse_ini_file,php_ini_loaded_file"

	ini := writeIni(t, "memory_limit = 96M", "disable_functions = "+disabled, "error_log = \"C:\\caf\xe9.log\"")

	got, err := New(phpexectest.Build(t)).Settings(t.Context(), ini)
	if err != nil {
		t.Fatalf("Settings with %s: %v", ini, err)
	}

	for name, value := range map[string]string{"memory_limit": "96M", "disable_functions": disabled, "error_log": "C:\\caf\ufffd.log"} {
		if got[name] != value {
			t.Errorf("Settings with %s: %s = %q, want %q", ini, name, got[name], value)
		}
	}
}

// TestPHP_SettingsOfTheCLIAreThoseOfTheIni reads the settings that PHP's CLI
// gives itself over any php.ini: a web script runs with those of the php.ini,
// and they are the ones that the user wrote.
func TestPHP_SettingsOfTheCLIAreThoseOfTheIni(t *testing.T) {
	t.Parallel()

	ini := writeIni(t, "max_execution_time = 120", "max_input_time = 60", "output_buffering = 4096", "html_errors = On")

	got, err := New(phpexectest.Build(t)).Settings(t.Context(), ini)
	if err != nil {
		t.Fatalf("Settings with %s: %v", ini, err)
	}

	want := map[string]string{
		"max_execution_time": "120",
		"max_input_time":     "60",
		"output_buffering":   "4096",
		"html_errors":        "1",
		"implicit_flush":     "1", // The php.ini says nothing of it, so it is the one of the CLI.
	}

	for name, value := range want {
		if got[name] != value {
			t.Errorf("Settings with %s: %s = %q, want %q", ini, name, got[name], value)
		}
	}
}

func TestPHP_SettingsWithNoIniDisableNothing(t *testing.T) {
	t.Parallel()

	got, err := New(phpexectest.Build(t)).Settings(t.Context(), "")
	if value, found := got["disable_functions"]; err != nil || !found || value != "" {
		t.Errorf("Settings with no php.ini: disable_functions = %q, %t, %v; want an empty value", value, found, err)
	}
}

func TestPHP_ModulesAndSettingsReadPastAStartupWarningOnStdout(t *testing.T) {
	t.Parallel()

	ini := writeIni(t, "extension_dir = "+extDir(t), "extension=gd", "memory_limit = 96M")
	php := New(phpexectest.Build(t))

	modules, err := php.Modules(t.Context(), ini)
	if err != nil {
		t.Fatalf("Modules with gd missing: %v", err)
	}

	if diff := cmp.Diff(builtins(), modules); diff != "" {
		t.Errorf("Modules with gd missing (-want +got):\n%s", diff)
	}

	settings, err := php.Settings(t.Context(), ini)
	if err != nil || settings["memory_limit"] != "96M" {
		t.Errorf("Settings with gd missing: memory_limit = %q, %v; want 96M", settings["memory_limit"], err)
	}
}

func TestPHP_CheckStartupPassesACleanIni(t *testing.T) {
	t.Parallel()

	ini := writeIni(t, "extension_dir = "+extDir(t, "php_curl.dll"), "extension=curl", "memory_limit = 256M")

	if err := New(phpexectest.Build(t)).CheckStartup(t.Context(), ini); err != nil {
		t.Errorf("CheckStartup with %s = %v, want nil", ini, err)
	}
}

func TestPHP_CheckStartupPassesADeprecation(t *testing.T) {
	t.Parallel()

	ini := writeIni(t, `phpv_test.deprecated = "PHP Startup: Directive 'report_memleaks' is deprecated"`)

	if err := New(phpexectest.Build(t)).CheckStartup(t.Context(), ini); err != nil {
		t.Errorf("CheckStartup with a deprecation = %v, want nil", err)
	}
}

func TestPHP_CheckStartupFailsWithPHPsLine(t *testing.T) {
	t.Parallel()

	dir := extDir(t)

	tests := []struct {
		name  string
		lines []string
		want  func(ini string) string
	}{
		{
			name:  "missing_dll_with_display_off_and_a_log",
			lines: []string{"extension_dir = " + dir, "extension=gd", "display_errors = Off", "log_errors = On"},
			want:  func(string) string { return missingDLL(dir) },
		},
		{
			name:  "syntax_error",
			lines: []string{"memory_limit = 64M", "x = )"},
			want:  func(ini string) string { return "PHP:  syntax error, unexpected ')' in " + ini + " on line 2" },
		},
		{
			name:  "forced_startup_error",
			lines: []string{`phpv_test.startup_error = "a broken setting"`},
			want:  func(string) string { return "Warning: PHP Startup: a broken setting in Unknown on line 0" },
		},
	}

	exe := phpexectest.Build(t)

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ini := writeIni(t, tc.lines...)

			err := New(exe).CheckStartup(t.Context(), ini)

			startup, ok := errors.AsType[*StartupError](err)
			if !ok {
				t.Fatalf("CheckStartup with %q = %v, want a *StartupError", tc.lines, err)
			}

			if diff := cmp.Diff([]string{tc.want(ini)}, startup.Lines); diff != "" || startup.Exe != exe || startup.Ini != ini {
				t.Errorf("CheckStartup with %q: Exe %s, Ini %s, Lines (-want +got):\n%s", tc.lines, startup.Exe, startup.Ini, diff)
			}
		})
	}
}

func TestPHP_LeavesOutTheIniVariablesOfItsEnvironment(t *testing.T) {
	t.Parallel()

	scan := t.TempDir()
	if err := os.WriteFile(filepath.Join(scan, "broken.ini"), []byte("memory_limit = 1G\nx = )\n"), 0o600); err != nil {
		t.Fatalf("write broken.ini: %v", err)
	}

	php := New(phpexectest.Build(t))
	php.environ = func() []string {
		return append(os.Environ(), "PHP_INI_SCAN_DIR="+scan, "PHPRC="+scan)
	}

	ini := writeIni(t, "precision = 10")

	if err := php.CheckStartup(t.Context(), ini); err != nil {
		t.Errorf("CheckStartup with PHP_INI_SCAN_DIR at a broken ini = %v, want nil", err)
	}

	got, err := php.Settings(t.Context(), ini)
	if err != nil || got["memory_limit"] != "128M" {
		t.Errorf("Settings with PHP_INI_SCAN_DIR at a broken ini: memory_limit = %q, %v; want the default 128M", got["memory_limit"], err)
	}
}

// writeScript writes lines into a new script file for the fake PHP, which
// runs one directive on each line, and returns its path.
func writeScript(t *testing.T, lines ...string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "composer.phar")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	return path
}

func TestPHP_ScriptReturnsWhatTheFilePrintsOnStdout(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "stdout Composer version 2.11.4 2026-12-10", "stderr a notice", "stdout a second line")

	got, err := New(phpexectest.Build(t)).Script(t.Context(), "", script)
	if err != nil {
		t.Fatalf("Script of %s: %v", script, err)
	}

	if want := "Composer version 2.11.4 2026-12-10\na second line\n"; got != want {
		t.Errorf("Script of %s = %q, want %q: stderr is not part of it", script, got, want)
	}
}

func TestPHP_ScriptPassesItsArgumentsToTheFile(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "args")

	got, err := New(phpexectest.Build(t)).Script(t.Context(), "", script, "--version", "--no-ansi", "a b", "-n")
	if err != nil {
		t.Fatalf("Script of %s with arguments: %v", script, err)
	}

	if want := "--version\n--no-ansi\na b\n-n\n"; got != want {
		t.Errorf("Script of %s with arguments = %q, want each argument on a line, one that looks like a PHP option included: %q", script, got, want)
	}
}

func TestPHP_ScriptRunsWithTheIniOrWithNone(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "setting memory_limit")
	ini := writeIni(t, "memory_limit = 256M")
	php := New(phpexectest.Build(t))

	tests := []struct {
		name string
		ini  string
		want string
	}{
		{name: "with_an_ini", ini: ini, want: "256M\n"},
		{name: "without_an_ini", ini: "", want: "128M\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := php.Script(t.Context(), tc.ini, script)
			if err != nil || got != tc.want {
				t.Errorf("Script of %s with ini %q = %q, %v; want %q", script, tc.ini, got, err, tc.want)
			}
		})
	}
}

func TestPHP_ScriptLeavesOutTheIniVariablesOfItsEnvironment(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "env PHPRC", "env PHP_INI_SCAN_DIR", "env PHPV_OTHER")

	php := New(phpexectest.Build(t))
	php.environ = func() []string {
		return append(os.Environ(), "PHPRC=C:\\php", "phprc=C:\\lower", "PHP_INI_SCAN_DIR=C:\\scan", "PHPV_OTHER=kept")
	}

	got, err := php.Script(t.Context(), "", script)
	if err != nil {
		t.Fatalf("Script of %s: %v", script, err)
	}

	if want := "PHPRC is not set\nPHP_INI_SCAN_DIR is not set\nPHPV_OTHER=kept\n"; got != want {
		t.Errorf("Script of %s with PHPRC and PHP_INI_SCAN_DIR in its environment = %q, want %q", script, got, want)
	}
}

func TestPHP_ScriptFailsWithWhatPHPPrintedOnStderrWhenItExitsWithACode(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "stdout half an answer", "stderr Composer needs PHP 7.2.5", "exit 3")
	exe := phpexectest.Build(t)

	got, err := New(exe).Script(t.Context(), "", script)

	if got != "" || err == nil || !strings.Contains(err.Error(), "exit code 3") || !strings.Contains(err.Error(), "Composer needs PHP 7.2.5") ||
		!strings.Contains(err.Error(), exe) {
		t.Errorf("Script of a file that exits with 3 = %q, %v; want no output, and an error with the exit code, stderr and the path of PHP", got, err)
	}
}

func TestPHP_ScriptFailsWhenPHPCannotRunTheFile(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing.phar")

	if got, err := New(phpexectest.Build(t)).Script(t.Context(), "", missing); err == nil || got != "" {
		t.Errorf("Script of %s = %q, %v; want an error: PHP could not open the file", missing, got, err)
	}

	if got, err := New(filepath.Join(t.TempDir(), "php.exe")).Script(t.Context(), "", missing); err == nil || got != "" {
		t.Errorf("Script with no php.exe = %q, %v; want an error: PHP does not start", got, err)
	}
}

func TestPHP_ScriptStopsWhenItsContextEnds(t *testing.T) {
	t.Parallel()

	script := writeScript(t, "wait "+filepath.Join(t.TempDir(), "never"))
	ctx, cancel := context.WithCancel(t.Context())

	cancel()

	if _, err := New(phpexectest.Build(t)).Script(ctx, "", script); !errors.Is(err, context.Canceled) {
		t.Errorf("Script with a canceled context = %v, want an error that wraps context.Canceled", err)
	}
}
