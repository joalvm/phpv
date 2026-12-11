package phpexec

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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

func TestPHP_LoadedIniNamesThePhpIniBesidePHP(t *testing.T) {
	t.Parallel()

	php, dir := placeFake(t)
	ini := writeFile(t, dir, "php.ini", "memory_limit = 1G")

	got, err := php.LoadedIni(t.Context())
	if err != nil {
		t.Fatalf("LoadedIni with a php.ini beside php.exe: %v", err)
	}

	if diff := cmp.Diff(LoadedIni{File: ini}, got); diff != "" {
		t.Errorf("LoadedIni with a php.ini beside php.exe and no extra files (-want +got):\n%s", diff)
	}
}

func TestPHP_LoadedIniHasNoFileWhenPHPLoadsNone(t *testing.T) {
	t.Parallel()

	php, _ := placeFake(t)

	got, err := php.LoadedIni(t.Context())
	if err != nil {
		t.Fatalf("LoadedIni with no php.ini: %v", err)
	}

	if diff := cmp.Diff(LoadedIni{}, got); diff != "" {
		t.Errorf("LoadedIni with no php.ini anywhere (-want +got):\n%s", diff)
	}
}

func TestPHP_LoadedIniListsTheExtraFilesInTheOrderPHPParsesThem(t *testing.T) {
	t.Parallel()

	scan := t.TempDir()
	second := writeFile(t, scan, "b.ini", "memory_limit = 2G")
	first := writeFile(t, scan, "a.ini", "memory_limit = 1G")

	php, dir := placeFake(t, "PHP_INI_SCAN_DIR="+scan)
	ini := writeFile(t, dir, "php.ini", "memory_limit = 3G")

	got, err := php.LoadedIni(t.Context())
	if err != nil {
		t.Fatalf("LoadedIni with PHP_INI_SCAN_DIR at two ini files: %v", err)
	}

	want := LoadedIni{File: ini, ScanDir: scan, Additional: []string{first, second}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("LoadedIni with PHP_INI_SCAN_DIR at two ini files (-want +got):\n%s", diff)
	}
}

func TestPHP_LoadedIniKeepsThePHPRCOfItsEnvironment(t *testing.T) {
	t.Parallel()

	rc := t.TempDir()
	other := writeFile(t, rc, "php.ini", "memory_limit = 2G")

	php, dir := placeFake(t, "PHPRC="+rc)
	writeFile(t, dir, "php.ini", "memory_limit = 1G")

	// A shell hands PHP its PHPRC, and PHP loads the php.ini there, where
	// every other run of phpexec leaves PHPRC out.
	got, err := php.LoadedIni(t.Context())
	if err != nil || got.File != other {
		t.Errorf("LoadedIni with PHPRC at another php.ini = %+v, %v; want the file %s", got, err, other)
	}
}

func TestPHP_LoadedIniFailsWithAStartupErrorWhenPHPDoesNotStart(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		code  int
		lines []string
	}{
		{name: "with_its_lines", code: 1, lines: []string{"VCRUNTIME140.dll was not found", "try again"}},
		{name: "with_no_line", code: 3221225781},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			php, dir := placeFake(t)
			phpexectest.Refuse(t, dir, tc.code, tc.lines...)

			got, err := php.LoadedIni(t.Context())

			startup, ok := errors.AsType[*StartupError](err)
			if !ok {
				t.Fatalf("LoadedIni of a PHP that exits with %d = %+v, %v; want a *StartupError", tc.code, got, err)
			}

			want := StartupError{Exe: php.exe, Shell: true, Lines: tc.lines, ExitCode: tc.code}
			if diff := cmp.Diff(want, *startup); diff != "" || got.File != "" {
				t.Errorf("LoadedIni of a PHP that exits with %d: file %q, error (-want +got):\n%s", tc.code, got.File, diff)
			}
		})
	}
}

func TestPHP_LoadedIniFailsWithAPlainErrorWhenPHPCannotRun(t *testing.T) {
	t.Parallel()

	php, dir := placeFake(t)
	if err := os.Remove(filepath.Join(dir, "php.exe")); err != nil {
		t.Fatal(err)
	}

	_, err := php.LoadedIni(t.Context())
	if _, startup := errors.AsType[*StartupError](err); err == nil || startup {
		t.Errorf("LoadedIni with no php.exe = %v, want an error that is no *StartupError: PHP did not run", err)
	}
}

func TestPHP_LoadedIniStopsWhenItsContextEnds(t *testing.T) {
	t.Parallel()

	php, _ := placeFake(t)
	ctx, cancel := context.WithCancel(t.Context())

	cancel()

	if _, err := php.LoadedIni(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("LoadedIni with a canceled context = %v, want an error that wraps context.Canceled", err)
	}
}

func TestParseLoadedIni(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		stdout  string
		want    LoadedIni
		wantErr bool
	}{
		{
			name: "a_file_and_no_extra",
			stdout: "Configuration File (php.ini) Path: C:\\Windows\n" +
				"Loaded Configuration File:         C:\\php 8\\php.ini\n" +
				"Scan for additional .ini files in: (none)\n" +
				"Additional .ini files parsed:      (none)\n",
			want: LoadedIni{File: `C:\php 8\php.ini`},
		},
		{
			name: "no_file",
			stdout: "Configuration File (php.ini) Path: C:\\Windows\n" +
				"Loaded Configuration File:         (none)\n" +
				"Scan for additional .ini files in: (none)\n" +
				"Additional .ini files parsed:      (none)\n",
			want: LoadedIni{},
		},
		{
			name: "extra_files_one_after_the_other",
			stdout: "Configuration File (php.ini) Path: C:\\Windows\n" +
				"Loaded Configuration File:         C:\\php\\php.ini\n" +
				"Scan for additional .ini files in: C:\\scan one;C:\\scan two\n" +
				"Additional .ini files parsed:      C:\\scan one\\a.ini,\n" +
				"C:\\scan two\\b.ini,\n" +
				"C:\\scan two\\c.ini\n",
			want: LoadedIni{
				File:       `C:\php\php.ini`,
				ScanDir:    `C:\scan one;C:\scan two`,
				Additional: []string{`C:\scan one\a.ini`, `C:\scan two\b.ini`, `C:\scan two\c.ini`},
			},
		},
		{
			name: "windows_line_ends_and_a_warning_before_the_report",
			stdout: "\r\nWarning: PHP Startup: Unable to load dynamic library 'x' in Unknown on line 0\r\n" +
				"Configuration File (php.ini) Path: C:\\Windows\r\n" +
				"Loaded Configuration File:         C:\\php\\php.ini\r\n" +
				"Scan for additional .ini files in: C:\\scan\r\n" +
				"Additional .ini files parsed:      C:\\scan\\a.ini\r\n",
			want: LoadedIni{File: `C:\php\php.ini`, ScanDir: `C:\scan`, Additional: []string{`C:\scan\a.ini`}},
		},
		{
			name: "php_85_puts_double_quotes_around_a_path_but_not_around_the_parsed_files",
			stdout: "Configuration File (php.ini) Path: \"\"\n" +
				"Loaded Configuration File:         \"C:\\phpv José\\current\\php.ini\"\n" +
				"Scan for additional .ini files in: \"C:\\scan, one\"\n" +
				"Additional .ini files parsed:      C:\\scan, one\\10-a.ini,\n" +
				"C:\\scan, one\\20-b,c.ini\n\n",
			want: LoadedIni{
				File:       `C:\phpv José\current\php.ini`,
				ScanDir:    `C:\scan, one`,
				Additional: []string{`C:\scan, one\10-a.ini`, `C:\scan, one\20-b,c.ini`},
			},
		},
		{
			name:   "a_quote_that_does_not_close_stays",
			stdout: "Loaded Configuration File:         \"C:\\php\\php.ini\n",
			want:   LoadedIni{File: `"C:\php\php.ini`},
		},
		{name: "nothing_printed", stdout: "", wantErr: true},
		{name: "no_loaded_line", stdout: "Configuration File (php.ini) Path: C:\\Windows\n", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseLoadedIni(tc.stdout)
			if (err != nil) != tc.wantErr {
				t.Fatalf("parseLoadedIni(%q) error = %v, want an error: %v", tc.stdout, err, tc.wantErr)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("parseLoadedIni(%q) (-want +got):\n%s", tc.stdout, diff)
			}
		})
	}
}
