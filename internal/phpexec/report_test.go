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

// placeFake links the fake PHP into a new folder as php.exe, the folder where
// PHP looks for its php.ini, and returns the PHP and the folder. Its
// environment is empty but for one variable, so the real one never leaks in.
func placeFake(t *testing.T, environ ...string) (PHP, string) {
	t.Helper()

	dir := t.TempDir()
	exe := filepath.Join(dir, "php.exe")

	if err := os.Link(phpexectest.Build(t), exe); err != nil {
		t.Fatalf("link the fake PHP into %s: %v", dir, err)
	}

	php := NewWithEnviron(exe, func() []string { return append([]string{"PHPV_TESTING=1"}, environ...) })

	return php, dir
}

// writeFile writes lines into the file name of dir, and returns its path.
func writeFile(t *testing.T, dir, name string, lines ...string) string {
	t.Helper()

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	return path
}

// unableToLoad returns the line that PHP prints for an extension of the
// php.ini whose DLL it cannot find in ext, as the fake prints it.
func unableToLoad(ext, name string) string {
	return "Warning: PHP Startup: Unable to load dynamic library '" + name + "' (tried: " +
		filepath.Join(ext, name) + " (The specified module could not be found), " +
		filepath.Join(ext, "php_"+name+".dll") + " (The specified module could not be found)) in Unknown on line 0"
}

// failedLoading returns the line that PHP prints for a Zend extension of the
// php.ini whose DLL it cannot find in ext, as the fake prints it.
func failedLoading(ext, name string) string {
	return "Warning: Failed loading Zend extension '" + name + "' (tried: " +
		filepath.Join(ext, name) + " (The specified module could not be found), " +
		filepath.Join(ext, "php_"+name+".dll") + " (The specified module could not be found)) in Unknown on line 0"
}

func TestPHP_ReportNamesThePhpIniBesidePHPAndItsModules(t *testing.T) {
	t.Parallel()

	php, dir := placeFake(t)
	ini := writeFile(t, dir, "php.ini", "memory_limit = 1G")

	got, err := php.Report(t.Context())
	if err != nil {
		t.Fatalf("Report with a php.ini beside php.exe: %v", err)
	}

	if diff := cmp.Diff(LoadedIni{File: ini}, got.Ini); diff != "" {
		t.Errorf("Report.Ini with a php.ini beside php.exe and no extra files (-want +got):\n%s", diff)
	}

	// php -m of the same PHP names the same modules.
	want, err := php.Modules(t.Context(), ini)
	if err != nil {
		t.Fatalf("Modules with the php.ini of the report: %v", err)
	}

	if diff := cmp.Diff(want, got.Modules); diff != "" || len(got.Problems) != 0 {
		t.Errorf("Report.Modules with problems %q (-php -m +report):\n%s", got.Problems, diff)
	}
}

func TestPHP_ReportHasNoFileWhenPHPLoadsNone(t *testing.T) {
	t.Parallel()

	php, _ := placeFake(t)

	got, err := php.Report(t.Context())
	if err != nil {
		t.Fatalf("Report with no php.ini: %v", err)
	}

	if diff := cmp.Diff(LoadedIni{}, got.Ini); diff != "" || len(got.Modules) == 0 {
		t.Errorf("Report with no php.ini anywhere: modules %q, ini (-want +got):\n%s", got.Modules, diff)
	}
}

func TestPHP_ReportListsTheExtraFilesInTheOrderPHPParsesThem(t *testing.T) {
	t.Parallel()

	scan := t.TempDir()
	second := writeFile(t, scan, "b.ini", "memory_limit = 2G")
	first := writeFile(t, scan, "a.ini", "memory_limit = 1G")

	php, dir := placeFake(t, "PHP_INI_SCAN_DIR="+scan)
	ini := writeFile(t, dir, "php.ini", "memory_limit = 3G")

	got, err := php.Report(t.Context())
	if err != nil {
		t.Fatalf("Report with PHP_INI_SCAN_DIR at two ini files: %v", err)
	}

	want := LoadedIni{File: ini, ScanDir: scan, Additional: []string{first, second}}
	if diff := cmp.Diff(want, got.Ini); diff != "" {
		t.Errorf("Report.Ini with PHP_INI_SCAN_DIR at two ini files (-want +got):\n%s", diff)
	}
}

func TestPHP_ReportNamesAScanFolderThatHoldsNoIniFile(t *testing.T) {
	t.Parallel()

	scan := t.TempDir()
	writeFile(t, scan, "notes.txt", "not an ini file")

	php, dir := placeFake(t, "PHP_INI_SCAN_DIR="+scan)
	ini := writeFile(t, dir, "php.ini", "memory_limit = 3G")

	got, err := php.Report(t.Context())
	if err != nil {
		t.Fatalf("Report with PHP_INI_SCAN_DIR at a folder with no ini file: %v", err)
	}

	if diff := cmp.Diff(LoadedIni{File: ini, ScanDir: scan}, got.Ini); diff != "" {
		t.Errorf("Report.Ini with PHP_INI_SCAN_DIR at a folder with no ini file (-want +got):\n%s", diff)
	}
}

func TestPHP_ReportKeepsThePHPRCOfItsEnvironment(t *testing.T) {
	t.Parallel()

	rc := t.TempDir()
	other := writeFile(t, rc, "php.ini", "memory_limit = 2G")

	php, dir := placeFake(t, "PHPRC="+rc)
	writeFile(t, dir, "php.ini", "memory_limit = 1G")

	// A shell hands PHP its PHPRC, and PHP loads the php.ini there, where
	// every other run of phpexec leaves PHPRC out.
	got, err := php.Report(t.Context())
	if err != nil || got.Ini.File != other {
		t.Errorf("Report with PHPRC at another php.ini = %+v, %v; want the file %s", got.Ini, err, other)
	}
}

func TestPHP_ReportListsTheModulesThatAShellLoads(t *testing.T) {
	t.Parallel()

	php, dir := placeFake(t)
	ext := t.TempDir()
	writeFile(t, ext, "php_curl.dll")
	writeFile(t, ext, "php_xdebug.dll")
	ini := writeFile(t, dir, "php.ini", "extension_dir = "+ext, "extension = curl", "zend_extension = xdebug")
	phpexectest.BuildIn(t, dir, "redis")
	phpexectest.LeaveOut(t, dir, "Zend OPcache")

	got, err := php.Report(t.Context())
	if err != nil {
		t.Fatalf("Report with a php.ini that turns curl and xdebug on: %v", err)
	}

	for _, module := range []string{"Core", "curl", "redis", "xdebug"} {
		if !slices.Contains(got.Modules, module) {
			t.Errorf("Report.Modules = %q, want it to list %s", got.Modules, module)
		}
	}

	if slices.Contains(got.Modules, "Zend OPcache") || !slices.IsSorted(got.Modules) {
		t.Errorf("Report.Modules = %q, want it sorted and without Zend OPcache, which this build lacks", got.Modules)
	}

	// The extensions come from the php.ini beside php.exe, which PHP reads
	// for a shell but not for the settings that phpv writes: those run with
	// -n. php -m of that php.ini lists the same modules.
	if plain, err := php.Modules(t.Context(), ""); err != nil || slices.Contains(plain, "curl") {
		t.Errorf("Modules(\"\") = %q, %v, want a list without curl: only a shell reads the php.ini", plain, err)
	}

	want, err := php.Modules(t.Context(), ini)
	if diff := cmp.Diff(want, got.Modules); err != nil || diff != "" {
		t.Errorf("Report.Modules with the php.ini that php -m reads, %v (-php -m +report):\n%s", err, diff)
	}
}

func TestPHP_ReportGivesTheStartupLinesAndStillItsData(t *testing.T) {
	t.Parallel()

	php, dir := placeFake(t)
	ext := t.TempDir()
	writeFile(t, ext, "php_curl.dll")
	ini := writeFile(t, dir, "php.ini",
		"extension_dir = "+ext,
		"extension = curl",
		"extension = missing",
		"zend_extension = gone",
		"phpv_test.deprecated = a deprecation is no problem",
	)

	got, err := php.Report(t.Context())
	if err != nil {
		t.Fatalf("Report with an extension that does not load: %v", err)
	}

	// PHP loads the Zend extensions first, and prints their lines first.
	wantProblems := []string{failedLoading(ext, "gone"), unableToLoad(ext, "missing")}
	if diff := cmp.Diff(wantProblems, got.Problems); diff != "" {
		t.Errorf("Report.Problems with two extensions that do not load (-want +got):\n%s", diff)
	}

	if got.Ini.File != ini || !slices.Contains(got.Modules, "curl") || slices.Contains(got.Modules, "missing") {
		t.Errorf("Report with two extensions that do not load: file %q, modules %q; want %q, and curl but not missing", got.Ini.File, got.Modules, ini)
	}
}

func TestPHP_ReportGivesTheSyntaxErrorOfThePhpIni(t *testing.T) {
	t.Parallel()

	php, dir := placeFake(t)
	ini := writeFile(t, dir, "php.ini", "error_log = a b)")

	got, err := php.Report(t.Context())
	if err != nil {
		t.Fatalf("Report with a php.ini that has a syntax error: %v", err)
	}

	want := []string{"PHP:  syntax error, unexpected ')' in " + ini + " on line 1"}
	if diff := cmp.Diff(want, got.Problems); diff != "" || got.Ini.File != ini {
		t.Errorf("Report with a syntax error in %s: file %q, problems (-want +got):\n%s", ini, got.Ini.File, diff)
	}
}

// TestPHP_ReportReadsAPHPWhosePhpIniDisablesTheFunctionsItCalls writes the
// list of a hardened php.ini. PHP 8 has no such function at all then, so a
// call ends PHP with 255, and the doctor would say that a PHP that works does
// not start.
func TestPHP_ReportReadsAPHPWhosePhpIniDisablesTheFunctionsItCalls(t *testing.T) {
	t.Parallel()

	php, dir := placeFake(t)
	ini := writeFile(t, dir, "php.ini", "disable_functions = exec,getenv,php_ini_loaded_file,php_ini_scanned_files")

	got, err := php.Report(t.Context())
	if err != nil {
		t.Fatalf("Report of a PHP whose php.ini disables getenv: %v", err)
	}

	if got.Ini.File != ini {
		t.Errorf("Report of a PHP whose php.ini disables getenv names %q, want %q", got.Ini.File, ini)
	}
}

func TestPHP_ReportStartsPHPOnceAsAShellDoes(t *testing.T) {
	t.Parallel()

	php, dir := placeFake(t)
	runs := phpexectest.WatchRuns(t, dir)

	if _, err := php.Report(t.Context()); err != nil {
		t.Fatalf("Report: %v", err)
	}

	got := runs()
	if len(got) != 1 {
		t.Fatalf("Report started PHP %d times: %q; want once", len(got), got)
	}

	// -n and -c would make PHP read no php.ini, or the one of phpv: the
	// report is of what a terminal gets.
	args := strings.Fields(got[0])
	for _, flag := range []string{"-n", "-c"} {
		if slices.Contains(args, flag) {
			t.Errorf("Report ran php %s, want no %s: PHP must read its files as a shell does", got[0], flag)
		}
	}

	wantFlags := []string{"-d", "display_startup_errors=1", "-d", "display_errors=stderr", "-d", "error_reporting=-1", "-d", "log_errors=0"}
	if len(args) < len(wantFlags) || !slices.Equal(wantFlags, args[:len(wantFlags)]) {
		t.Errorf("Report ran php %s, want it to start with the flags %q that make PHP print its startup lines", got[0], wantFlags)
	}
}

func TestPHP_ReportFailsWithAStartupErrorWhenPHPDoesNotStart(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		code  int
		lines []string
	}{
		{name: "with_its_lines", code: 1, lines: []string{"VCRUNTIME140.dll was not found", "try again"}},
		{name: "with_no_line", code: 53},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			php, dir := placeFake(t)
			phpexectest.Refuse(t, dir, tc.code, tc.lines...)

			got, err := php.Report(t.Context())

			startup, ok := errors.AsType[*StartupError](err)
			if !ok {
				t.Fatalf("Report of a PHP that exits with %d = %+v, %v; want a *StartupError", tc.code, got, err)
			}

			want := StartupError{Exe: php.exe, Shell: true, Lines: tc.lines, ExitCode: tc.code}
			if diff := cmp.Diff(want, *startup); diff != "" || got.Ini.File != "" || got.Modules != nil {
				t.Errorf("Report of a PHP that exits with %d: %+v, error (-want +got):\n%s", tc.code, got, diff)
			}
		})
	}
}

func TestPHP_ReportFailsWithAPlainErrorWhenPHPCannotRun(t *testing.T) {
	t.Parallel()

	php, dir := placeFake(t)
	if err := os.Remove(filepath.Join(dir, "php.exe")); err != nil {
		t.Fatal(err)
	}

	_, err := php.Report(t.Context())
	if _, startup := errors.AsType[*StartupError](err); err == nil || startup {
		t.Errorf("Report with no php.exe = %v, want an error that is no *StartupError: PHP did not run", err)
	}
}

func TestPHP_ReportFailsWithAPlainErrorWhenPHPExitsWith0AndPrintsNoReport(t *testing.T) {
	t.Parallel()

	php, dir := placeFake(t)
	phpexectest.Refuse(t, dir, 0)

	got, err := php.Report(t.Context())
	if _, startup := errors.AsType[*StartupError](err); err == nil || startup {
		t.Errorf("Report of a PHP that exits with 0 and prints nothing = %+v, %v, want an error that is no *StartupError", got, err)
	}
}

func TestPHP_ReportStopsWhenItsContextEnds(t *testing.T) {
	t.Parallel()

	php, _ := placeFake(t)
	ctx, cancel := context.WithCancel(t.Context())

	cancel()

	if _, err := php.Report(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Report with a canceled context = %v, want an error that wraps context.Canceled", err)
	}
}

func TestParseReport(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		stdout  string
		stderr  string
		want    Report
		wantErr bool
	}{
		{
			name: "a_file_extra_files_and_modules_with_repeats",
			stdout: "ini:C:\\php 8\\php.ini\r\nscan:C:\\scan one;C:\\scan two\r\n" +
				"parsed:C:\\scan one\\a.ini\r\nparsed:C:\\scan two\\b,c.ini\r\n" +
				"module:Core\r\nmodule:Zend OPcache\r\nmodule:curl\r\nmodule:Zend OPcache\r\n",
			want: Report{
				Ini: LoadedIni{
					File:       `C:\php 8\php.ini`,
					ScanDir:    `C:\scan one;C:\scan two`,
					Additional: []string{`C:\scan one\a.ini`, `C:\scan two\b,c.ini`},
				},
				Modules: []string{"Core", "Zend OPcache", "curl"},
			},
		},
		{
			name:   "no_file",
			stdout: "ini:\r\nscan:\r\nmodule:Core\r\n",
			want:   Report{Modules: []string{"Core"}},
		},
		{
			name:   "startup_lines_on_both_streams_come_stdout_first",
			stdout: "\r\nWarning: PHP Startup: Unable to load dynamic library 'a' in Unknown on line 0\r\nini:C:\\php\\php.ini\r\nmodule:Core\r\n",
			stderr: "PHP:  syntax error, unexpected ')' in C:\\php\\php.ini on line 2\r\nWarning: Failed loading Zend extension 'b' in Unknown on line 0\r\n",
			want: Report{
				Ini:     LoadedIni{File: `C:\php\php.ini`},
				Modules: []string{"Core"},
				Problems: []string{
					"Warning: PHP Startup: Unable to load dynamic library 'a' in Unknown on line 0",
					"PHP:  syntax error, unexpected ')' in C:\\php\\php.ini on line 2",
					"Warning: Failed loading Zend extension 'b' in Unknown on line 0",
				},
			},
		},
		{
			name:   "a_deprecation_is_no_problem",
			stdout: "ini:C:\\php\\php.ini\r\nmodule:Core\r\n",
			stderr: "Deprecated: Directive 'x' is deprecated in Unknown on line 0\r\nPHP Deprecated:  y in Unknown on line 0\r\n",
			want:   Report{Ini: LoadedIni{File: `C:\php\php.ini`}, Modules: []string{"Core"}},
		},
		{
			name:   "a_path_that_says_syntax_error_is_no_problem",
			stdout: "ini:C:\\syntax error\\Warning: PHP Startup\\php.ini\r\nparsed:C:\\syntax error\\a.ini\r\nmodule:Core\r\n",
			want: Report{
				Ini:     LoadedIni{File: `C:\syntax error\Warning: PHP Startup\php.ini`, Additional: []string{`C:\syntax error\a.ini`}},
				Modules: []string{"Core"},
			},
		},
		{name: "nothing_printed", wantErr: true},
		{name: "no_ini_line", stdout: "module:Core\r\n", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseReport(tc.stdout, tc.stderr)
			if (err != nil) != tc.wantErr {
				t.Fatalf("parseReport(%q, %q) error = %v, want an error: %v", tc.stdout, tc.stderr, err, tc.wantErr)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("parseReport(%q, %q) (-want +got):\n%s", tc.stdout, tc.stderr, diff)
			}
		})
	}
}
