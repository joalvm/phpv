package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"
)

// iniReport returns what php --ini prints for the php.ini it loaded, the
// folders it scans and the files it parsed, each as PHP words it.
func iniReport(loaded, scanned, parsed string) string {
	return "Configuration File (php.ini) Path: C:\\Windows\n" +
		"Loaded Configuration File:         " + loaded + "\n" +
		"Scan for additional .ini files in: " + scanned + "\n" +
		"Additional .ini files parsed:      " + parsed + "\n"
}

// writeFile writes lines into the file name of dir, and returns its path as
// the fake names it: the folder as written, a separator, and the name.
func writeFile(t *testing.T, dir, name string, lines ...string) string {
	t.Helper()

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	path := join(dir, name)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	return path
}

func TestRun_IniNamesTheFileOfOptionC(t *testing.T) {
	t.Parallel()

	ini := writeIni(t, "memory_limit = 1G")

	stdout, stderr, code := php(t, "", "-c", ini, "--ini")

	if diff := cmp.Diff(iniReport(ini, "(none)", "(none)"), stdout); diff != "" || stderr != "" || code != 0 {
		t.Errorf("php -c %s --ini stderr %q, exit %d, stdout (-want +got):\n%s", ini, stderr, code, diff)
	}
}

// iniPlaces tells which folders hold a php.ini: the one of php.exe, the one
// that PHPRC names, and the one that the registry value IniFilePath names.
// noPHPRC leaves PHPRC unset.
type iniPlaces struct {
	beside, inPHPRC, inRegistry, noPHPRC bool
}

// lay writes a php.ini in each folder that the places hold one, and returns
// the process that runs there and the file that each place holds, by the
// names "beside", "phprc" and "registry", and "" for "(none)".
func (p iniPlaces) lay(t *testing.T) (process, map[string]string) {
	t.Helper()

	dir, rcDir, registry := t.TempDir(), t.TempDir(), t.TempDir()
	found := map[string]string{"": "(none)"}

	if p.beside {
		found["beside"] = writeFile(t, dir, "php.ini", "memory_limit = 1G")
	}

	if p.inPHPRC {
		found["phprc"] = writeFile(t, rcDir, "php.ini", "memory_limit = 2G")
	}

	if p.inRegistry {
		found["registry"] = writeFile(t, registry, "php.ini", "memory_limit = 3G")
	}

	proc := process{dir: dir, phprc: rcDir, iniPath: registry}
	if p.noPHPRC {
		proc.phprc = ""
	}

	return proc, found
}

func TestRun_IniFindsThePhpIniWhereAShellDoes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		places   iniPlaces
		args     []string
		wantFrom string // "beside", "phprc", "registry", or "" for no file
	}{
		{name: "beside_php_exe_past_a_phprc_with_none", places: iniPlaces{beside: true}, wantFrom: "beside"},
		{name: "beside_php_exe_with_no_phprc", places: iniPlaces{beside: true, noPHPRC: true}, wantFrom: "beside"},
		{name: "phprc_before_php_exe", places: iniPlaces{beside: true, inPHPRC: true}, wantFrom: "phprc"},
		{name: "phprc_before_the_registry", places: iniPlaces{inPHPRC: true, inRegistry: true}, wantFrom: "phprc"},
		{name: "registry_before_php_exe", places: iniPlaces{beside: true, inRegistry: true}, wantFrom: "registry"},
		{name: "phprc_alone", places: iniPlaces{inPHPRC: true}, wantFrom: "phprc"},
		{name: "none_anywhere"},
		{name: "option_n_reads_none", places: iniPlaces{beside: true, inPHPRC: true}, args: []string{"-n"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			proc, found := tc.places.lay(t)

			stdout, stderr, code := phpScript(t, proc, append(tc.args, "--ini")...)

			if diff := cmp.Diff(iniReport(found[tc.wantFrom], "(none)", "(none)"), stdout); diff != "" || stderr != "" || code != 0 {
				t.Errorf("php %q --ini: stderr %q, exit %d, stdout (-want +got):\n%s", tc.args, stderr, code, diff)
			}
		})
	}
}

func TestRun_IniReadsAPhpCliIniBeforeAnyPhpIni(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		beside   []string
		inPHPRC  []string
		registry []string
		wantFrom string // "beside", "phprc" or "registry"
		wantFile string
	}{
		{name: "beside_php_exe_over_the_php_ini_there", beside: []string{"php.ini", "php-cli.ini"}, wantFrom: "beside", wantFile: "php-cli.ini"},
		{name: "beside_php_exe_over_the_php_ini_of_phprc", beside: []string{"php-cli.ini"}, inPHPRC: []string{"php.ini"}, wantFrom: "beside", wantFile: "php-cli.ini"},
		{name: "the_registry_over_the_php_ini_of_phprc", inPHPRC: []string{"php.ini"}, registry: []string{"php-cli.ini"}, wantFrom: "registry", wantFile: "php-cli.ini"},
		{name: "phprc_before_the_registry", inPHPRC: []string{"php-cli.ini"}, registry: []string{"php-cli.ini"}, wantFrom: "phprc", wantFile: "php-cli.ini"},
		{name: "a_php_ini_when_there_is_no_php_cli_ini", beside: []string{"php.ini"}, wantFrom: "beside", wantFile: "php.ini"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dirs := map[string]string{"beside": t.TempDir(), "phprc": t.TempDir(), "registry": t.TempDir()}
			for where, names := range map[string][]string{"beside": tc.beside, "phprc": tc.inPHPRC, "registry": tc.registry} {
				for _, name := range names {
					writeFile(t, dirs[where], name, "memory_limit = 1G")
				}
			}

			proc := process{dir: dirs["beside"], phprc: dirs["phprc"], iniPath: dirs["registry"]}
			want := iniReport(join(dirs[tc.wantFrom], tc.wantFile), "(none)", "(none)")

			stdout, stderr, code := phpScript(t, proc, "--ini")
			if diff := cmp.Diff(want, stdout); diff != "" || stderr != "" || code != 0 {
				t.Errorf("php --ini with php-cli.ini or php.ini in %v: stderr %q, exit %d, stdout (-want +got):\n%s", dirs, stderr, code, diff)
			}
		})
	}
}

// reportCode is the code that phpexec runs to read the files and the
// modules of one start, as far as the fake tells: it has the call that the
// fake answers by.
const reportCode = "echo php_ini_loaded_file();"

func TestRun_ReportPrintsTheFilesAndTheModulesOfOneStart(t *testing.T) {
	t.Parallel()

	dir, scan, ext := t.TempDir(), t.TempDir(), t.TempDir()
	ini := writeFile(t, dir, "php.ini", "extension_dir = "+ext, "extension = curl", "zend_extension = xdebug")
	second := writeFile(t, scan, "b.ini", "memory_limit = 2G")
	first := writeFile(t, scan, "a.ini", "memory_limit = 1G")
	writeDLLs(t, ext, "php_curl.dll", "php_xdebug.dll")

	stdout, stderr, code := phpScript(t, process{dir: dir, scanDir: scan}, append(checkFlags(), "-r", reportCode)...)

	if stderr != "" || code != 0 {
		t.Fatalf("php -r of the report: stderr %q, exit %d; want none, 0", stderr, code)
	}

	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	head := []string{"ini:" + ini, "scan:" + scan, "parsed:" + first, "parsed:" + second}

	if diff := cmp.Diff(head, lines[:len(head)]); diff != "" {
		t.Errorf("php -r of the report, its first lines (-want +got):\n%s", diff)
	}

	// A Zend extension is a module of PHP and a module of Zend, so it is
	// listed twice.
	for module, times := range map[string]int{"module:Core": 1, "module:curl": 1, "module:xdebug": 2, "module:Zend OPcache": 2} {
		if got := strings.Count(stdout, "\n"+module+"\n"); got != times {
			t.Errorf("php -r of the report lists %s %d times, want %d: %q", module, got, times, stdout)
		}
	}
}

func TestRun_ReportLeavesTheFileAndTheScanFolderEmptyWhereThereIsNone(t *testing.T) {
	t.Parallel()

	stdout, stderr, code := phpScript(t, process{dir: t.TempDir()}, "-r", reportCode)

	if !strings.HasPrefix(stdout, "ini:\nscan:\nmodule:") || stderr != "" || code != 0 {
		t.Errorf("php -r of the report with no php.ini and no scan folder = %q, stderr %q, exit %d; want ini: and scan: empty, then the modules", stdout, stderr, code)
	}
}

func TestRun_IniListsTheFilesOfTheScanFolderInNameOrder(t *testing.T) {
	t.Parallel()

	scan := t.TempDir()
	second := writeFile(t, scan, "b.ini", "memory_limit = 2G")
	first := writeFile(t, scan, "a.ini", "memory_limit = 1G")
	writeFile(t, scan, "notes.txt", "memory_limit = 3G")

	if err := os.Mkdir(filepath.Join(scan, "folder.ini"), 0o750); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := phpScript(t, process{scanDir: scan}, "--ini")

	want := iniReport("(none)", scan, first+",\n"+second)
	if diff := cmp.Diff(want, stdout); diff != "" || stderr != "" || code != 0 {
		t.Errorf("php --ini with PHP_INI_SCAN_DIR at a folder of two ini files: stderr %q, exit %d, stdout (-want +got):\n%s", stderr, code, diff)
	}
}

func TestRun_IniNamesTheScanFolderThatHoldsNoFile(t *testing.T) {
	t.Parallel()

	scan := t.TempDir()

	stdout, _, _ := phpScript(t, process{scanDir: scan}, "--ini")
	if want := iniReport("(none)", scan, "(none)"); stdout != want {
		t.Errorf("php --ini with PHP_INI_SCAN_DIR at an empty folder = %q, want %q", stdout, want)
	}

	// PHP skips the scan folder with -n, and does not name it.
	stdout, _, _ = phpScript(t, process{scanDir: scan}, "-n", "--ini")
	if want := iniReport("(none)", "(none)", "(none)"); stdout != want {
		t.Errorf("php -n --ini with PHP_INI_SCAN_DIR = %q, want %q", stdout, want)
	}
}

func TestRun_IniPrintsTheStartupErrorsFirst(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	ini := writeFile(t, dir, "php.ini", "extension_dir = ext", "extension = gd")

	stdout, _, code := phpScript(t, process{dir: dir}, "--ini")

	loaded := iniReport(ini, "(none)", "(none)")
	if !strings.HasSuffix(stdout, loaded) || !strings.Contains(stdout, "Unable to load dynamic library 'gd'") || code != 0 {
		t.Errorf("php --ini with an extension that has no DLL = %q, exit %d; want the warning of PHP, then %q", stdout, code, loaded)
	}
}

func TestRun_AScriptReadsThePhpIniBesidePhpExeWhenItGetsNoOption(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "php.ini", "memory_limit = 333M")

	script := writeScript(t, "setting memory_limit")

	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "no_option", args: []string{script}, want: "333M\n"},
		{name: "option_n", args: []string{"-n", script}, want: "128M\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			stdout, stderr, code := phpScript(t, process{dir: dir}, tc.args...)
			if stdout != tc.want || stderr != "" || code != 0 {
				t.Errorf("php %q beside a php.ini = %q, stderr %q, exit %d; want %q, no stderr, exit 0", tc.args, stdout, stderr, code, tc.want)
			}
		})
	}
}

func TestRun_RefusesToStartWhereTheRefusalFileIs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		text   string
		stderr string
		code   int
	}{
		{name: "an_exit_code_alone", text: "3221225781\n", code: 3221225781},
		{name: "an_exit_code_and_what_it_prints", text: "1\nVCRUNTIME140.dll was not found\nsecond line\n", stderr: "VCRUNTIME140.dll was not found\nsecond line\n", code: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, refusalFile), []byte(tc.text), 0o600); err != nil {
				t.Fatal(err)
			}

			stdout, stderr, code := phpScript(t, process{dir: dir}, "--ini")
			if stdout != "" || stderr != tc.stderr || code != tc.code {
				t.Errorf("php --ini beside a refusal %q = %q, stderr %q, exit %d; want no stdout, stderr %q, exit %d",
					tc.text, stdout, stderr, code, tc.stderr, tc.code)
			}
		})
	}
}

func TestRun_ARefusalFileWithNoExitCodeIsAFakeError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, refusalFile), []byte("not a code\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := phpScript(t, process{dir: dir}, "-n", "-m")
	if stdout != "" || !strings.HasPrefix(stderr, "fakephp: ") || code != 1 {
		t.Errorf("php -m beside a refusal with no exit code = %q, stderr %q, exit %d; want no stdout, a fakephp error, exit 1", stdout, stderr, code)
	}
}

func TestRun_ReportPrintsTheFilesInTheAnsiCodePageAndTheScanFolderAsTheEnvironmentHoldsIt(t *testing.T) {
	t.Parallel()

	dir, scan := filepath.Join(t.TempDir(), "phpv ñandú"), filepath.Join(t.TempDir(), "ñoño")
	ini := writeFile(t, dir, "php.ini", "memory_limit = 1G")
	extra := writeFile(t, scan, "a.ini", "memory_limit = 2G")

	stdout, stderr, code := phpScript(t, process{dir: dir, scanDir: scan, ansi: true}, "-r", reportCode)
	if stderr != "" || code != 0 {
		t.Fatalf("php -r of the report: stderr %q, exit %d; want none, 0", stderr, code)
	}

	// The scan folder is what getenv returns, which PHP gives in UTF-8, and
	// each file is a path that PHP prints in the ANSI code page.
	want := []string{"ini:" + toANSI(ini), "scan:" + scan, "parsed:" + toANSI(extra)}
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")

	if diff := cmp.Diff(want, lines[:len(want)]); diff != "" {
		t.Errorf("php -r of the report in the ANSI code page, its first lines (-want +got):\n%s", diff)
	}

	if utf8.ValidString(lines[0]) {
		t.Errorf("the php.ini line %q is valid UTF-8, want the ANSI bytes of its letters", lines[0])
	}
}
