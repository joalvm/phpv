package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform"
)

// skipUnlessANSIHoldsN skips the test of a path with an ñ in the code page of
// the machine, when the machine reads the byte that Windows-1252 gives to ñ
// as another letter.
func skipUnlessANSIHoldsN(t *testing.T) {
	t.Helper()

	if got := platform.FromANSI("\xf1"); got != "ñ" {
		t.Skipf("the ANSI code page of this machine reads the byte of ñ in Windows-1252 as %q", got)
	}
}

// iniRead runs the doctor over f and returns the result of php_ini_read.
func iniRead(t *testing.T, f fixture) Result {
	t.Helper()

	return result(t, f.service().Run(t.Context()), "php_ini_read")
}

// readyFake makes version 8.5 active, with the fake PHP and a php.ini, and
// returns the php.ini of phpv for it.
func readyFake(t *testing.T, f fixture) string {
	t.Helper()

	dir := f.activateFake(t, "8.5")

	return writeIni(t, f, filepath.Base(dir), "memory_limit = 1G\n")
}

func TestPHPIniRead_IsOkWhenPHPReadsThePhpIniOfPhpvThroughCurrent(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	own := readyFake(t, f)

	// The terminal runs php.exe of the current junction, so PHP names the
	// php.ini by that way, and the check finds it is the file of 8.5.
	want := Result{ID: "php_ini_read", Status: StatusOK, Message: Text{Key: "doctor.php_ini_read_ok", Args: []any{own}}}
	if diff := cmp.Diff(want, iniRead(t, f), ignoringTheScreen()); diff != "" {
		t.Errorf("php_ini_read with the php.ini of phpv beside php.exe (-want +got):\n%s", diff)
	}
}

func TestPHPIniRead_ShowsALetterBeyondASCIIInThePathThatPHPPrintsInTheAnsiCodePage(t *testing.T) {
	t.Parallel()

	skipUnlessANSIHoldsN(t)

	f := newFixture(t)
	own := readyFake(t, f)

	if !strings.Contains(own, "ñ") {
		t.Fatalf("the php.ini of phpv for the test, %s, has no letter beyond ASCII", own)
	}

	want := Result{ID: "php_ini_read", Status: StatusOK, Message: Text{Key: "doctor.php_ini_read_ok", Args: []any{own}}}
	if diff := cmp.Diff(want, iniRead(t, f.withEnviron(phpexectest.AnsiPaths())), ignoringTheScreen()); diff != "" {
		t.Errorf("php_ini_read with a PHP that prints its php.ini in the ANSI code page (-want +got):\n%s", diff)
	}
}

func TestPHPIniRead_NamesTheExtraFilesWhoseNamesPHPPrintsInTheAnsiCodePage(t *testing.T) {
	t.Parallel()

	skipUnlessANSIHoldsN(t)

	scan := filepath.Join(t.TempDir(), "ñoño")
	if err := os.Mkdir(scan, 0o750); err != nil {
		t.Fatal(err)
	}

	extra := writeFile(t, scan, "a.ini")

	f := newFixture(t)
	readyFake(t, f)

	want := Result{
		ID: "php_ini_read", Status: StatusProblem,
		Message: Text{Key: "doctor.php_ini_read_scan", Args: []any{extra}},
		Hint:    Text{Key: "doctor.php_ini_read_scan_hint", Args: []any{scan}},
		Items:   []string{extra},
	}
	if diff := cmp.Diff(want, iniRead(t, f.withEnviron(phpexectest.AnsiPaths(), "PHP_INI_SCAN_DIR="+scan)), ignoringTheScreen()); diff != "" {
		t.Errorf("php_ini_read with an extra file in a folder with an ñ, printed in the ANSI code page (-want +got):\n%s", diff)
	}
}

func TestPHPIniRead_IsOkWhenAPHPRCHoldsNoPhpIni(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	own := readyFake(t, f)

	// PHP looks past a PHPRC that has no php.ini.
	got := iniRead(t, f.withEnviron("PHPRC="+t.TempDir()))
	if got.Status != StatusOK || got.Message.Key != "doctor.php_ini_read_ok" || got.Message.Args[0] != own {
		t.Errorf("php_ini_read with a PHPRC that holds no php.ini = %+v, want ok with %s", got, own)
	}
}

func TestPHPIniRead_NamesAnotherPhpIniAndWhatPointsPHPToIt(t *testing.T) {
	t.Parallel()

	rc, registry := t.TempDir(), t.TempDir()
	rcIni := writeFile(t, rc, "php.ini")
	registryIni := writeFile(t, registry, "php.ini")

	tests := []struct {
		name    string
		environ []string
		file    string
		hint    Text
	}{
		{
			name:    "phprc",
			environ: []string{"PHPRC=" + rc},
			file:    rcIni,
			hint:    Text{Key: "doctor.php_ini_read_phprc_hint", Args: []any{rc}},
		},
		{
			name:    "phprc_spelled_in_lower_case",
			environ: []string{"phprc=" + rc},
			file:    rcIni,
			hint:    Text{Key: "doctor.php_ini_read_phprc_hint", Args: []any{rc}},
		},
		{
			name:    "the_registry_value_when_phprc_is_not_set",
			environ: []string{phpexectest.IniFilePath(registry)},
			file:    registryIni,
			hint:    Text{Key: "doctor.php_ini_read_registry_hint"},
		},
		{
			name:    "phprc_before_the_registry_value",
			environ: []string{phpexectest.IniFilePath(registry), "PHPRC=" + rc},
			file:    rcIni,
			hint:    Text{Key: "doctor.php_ini_read_phprc_hint", Args: []any{rc}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			own := readyFake(t, f)

			want := Result{
				ID: "php_ini_read", Status: StatusProblem,
				Message: Text{Key: "doctor.php_ini_read_other", Args: []any{tc.file, own}},
				Hint:    tc.hint,
				Items:   []string{tc.file},
			}
			if diff := cmp.Diff(want, iniRead(t, f.withEnviron(tc.environ...)), ignoringTheScreen()); diff != "" {
				t.Errorf("php_ini_read with %v (-want +got):\n%s", tc.environ, diff)
			}
		})
	}
}

// writeFile writes an empty php.ini-like file name in dir, "php.ini" for the
// php.ini of a folder, and returns its path.
func writeFile(t *testing.T, dir, name string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("memory_limit = 2G\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestPHPIniRead_NamesTheExtraFilesThatPHPParses(t *testing.T) {
	t.Parallel()

	scan := t.TempDir()
	second := writeFile(t, scan, "b.ini")
	first := writeFile(t, scan, "a.ini")

	f := newFixture(t)
	readyFake(t, f)

	want := Result{
		ID: "php_ini_read", Status: StatusProblem,
		Message: Text{Key: "doctor.php_ini_read_scan", Args: []any{first + ", " + second}},
		Hint:    Text{Key: "doctor.php_ini_read_scan_hint", Args: []any{scan}},
		Items:   []string{first, second},
	}
	if diff := cmp.Diff(want, iniRead(t, f.withEnviron("PHP_INI_SCAN_DIR="+scan)), ignoringTheScreen()); diff != "" {
		t.Errorf("php_ini_read with PHP_INI_SCAN_DIR at a folder of two .ini files (-want +got):\n%s", diff)
	}
}

func TestPHPIniRead_NamesAnotherPhpIniBeforeTheExtraFiles(t *testing.T) {
	t.Parallel()

	rc, scan := t.TempDir(), t.TempDir()
	rcIni := writeFile(t, rc, "php.ini")
	writeFile(t, scan, "a.ini")

	f := newFixture(t)
	own := readyFake(t, f)

	got := iniRead(t, f.withEnviron("PHPRC="+rc, "PHP_INI_SCAN_DIR="+scan))
	if got.Message.Key != "doctor.php_ini_read_other" || got.Message.Args[0] != rcIni || got.Message.Args[1] != own {
		t.Errorf("php_ini_read with another php.ini and extra files = %+v, want the problem of the other php.ini", got)
	}
}

func TestPHPIniRead_NamesTheIniThatPhpvWouldWriteWhenPHPReadsNone(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	dir := f.activateFake(t, "8.5")
	own := filepath.Join(dir, "php.ini")

	want := Result{
		ID: "php_ini_read", Status: StatusProblem,
		Message: Text{Key: "doctor.php_ini_read_none", Args: []any{own}},
		Hint:    Text{Key: "doctor.php_ini_read_none_hint"},
		Items:   []string{own},
	}
	if diff := cmp.Diff(want, iniRead(t, f), ignoringTheScreen()); diff != "" {
		t.Errorf("php_ini_read of a version with no php.ini (-want +got):\n%s", diff)
	}
}

func TestPHPIniRead_IsAProblemWhenTheActivePHPDoesNotStart(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		code    int
		lines   []string
		message Text
	}{
		{
			name:    "with_what_it_printed",
			code:    1,
			lines:   []string{"VCRUNTIME140.dll was not found", "try again"},
			message: Text{Key: "doctor.php_not_starting", Args: []any{"8.5", "VCRUNTIME140.dll was not found; try again"}},
		},
		{
			name:    "with_only_its_exit_code",
			code:    3221225781,
			message: Text{Key: "doctor.php_not_starting_code", Args: []any{"8.5", 3221225781}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			dir := f.activateFake(t, "8.5")
			phpexectest.Refuse(t, dir, tc.code, tc.lines...)

			want := Result{ID: "php_ini_read", Status: StatusProblem, Message: tc.message, Hint: Text{Key: "doctor.php_not_starting_hint"}}
			if diff := cmp.Diff(want, iniRead(t, f), ignoringTheScreen()); diff != "" {
				t.Errorf("php_ini_read of a PHP that exits with %d (-want +got):\n%s", tc.code, diff)
			}
		})
	}
}

func TestPHPIniRead_FailsWhenThereIsNoPHPToRun(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.activate(t, "8.5")

	got := iniRead(t, f)
	if got.Err == nil || got.Status != StatusProblem || got.Message.Key != "" {
		t.Errorf("php_ini_read of an active version with no php.exe = %+v, want a problem with the error that stopped it", got)
	}
}

func TestPHPIniRead_NamesAPhpCliIniBesidePHPAndTellsToDeleteIt(t *testing.T) {
	t.Parallel()

	rc, registry := t.TempDir(), t.TempDir()
	writeFile(t, rc, "php.ini")
	writeFile(t, registry, "php.ini")

	tests := []struct {
		name    string
		environ []string
	}{
		{name: "phprc_not_set"},
		{name: "phprc_with_a_php_ini", environ: []string{"PHPRC=" + rc}},
		{name: "phprc_with_no_php_ini", environ: []string{"PHPRC=" + t.TempDir()}},
		{name: "the_registry_value_with_a_php_ini", environ: []string{phpexectest.IniFilePath(registry)}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			own := readyFake(t, f)
			writeFile(t, filepath.Dir(own), "php-cli.ini")

			// PHP reads the php-cli.ini beside php.exe in place of every
			// php.ini, the one of phpv and the ones of PHPRC and the registry.
			file := filepath.Join(f.home.CurrentPath(), "php-cli.ini")
			want := Result{
				ID: "php_ini_read", Status: StatusProblem,
				Message: Text{Key: "doctor.php_ini_read_other", Args: []any{file, own}},
				Hint:    Text{Key: "doctor.php_ini_read_cli_hint"},
				Items:   []string{file},
			}
			if diff := cmp.Diff(want, iniRead(t, f.withEnviron(tc.environ...)), ignoringTheScreen()); diff != "" {
				t.Errorf("php_ini_read with a php-cli.ini beside php.exe and %v (-want +got):\n%s", tc.environ, diff)
			}
		})
	}
}

func TestJudgeIni_TellsAPhpCliIniByItsNameWhateverItsCase(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		file    string
		environ []string
		hint    Text
	}{
		{name: "lower_case", file: `C:\php\php-cli.ini`, hint: Text{Key: "doctor.php_ini_read_cli_hint"}},
		{name: "upper_case", file: `C:\php\PHP-CLI.INI`, hint: Text{Key: "doctor.php_ini_read_cli_hint"}},
		{name: "mixed_case_with_phprc", file: `D:\rc\Php-Cli.Ini`, environ: []string{`PHPRC=D:\rc`}, hint: Text{Key: "doctor.php_ini_read_cli_hint"}},
		{name: "another_php_ini_with_phprc", file: `D:\rc\php.ini`, environ: []string{`PHPRC=D:\rc`}, hint: Text{Key: "doctor.php_ini_read_phprc_hint", Args: []any{`D:\rc`}}},
		{name: "a_name_that_only_ends_so", file: `C:\php\my-php-cli.ini`, hint: Text{Key: "doctor.php_ini_read_registry_hint"}},
		{name: "a_php_ini_in_a_folder_named_so", file: `C:\php-cli.ini\php.ini`, hint: Text{Key: "doctor.php_ini_read_registry_hint"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := newFixture(t).withEnviron(tc.environ...).service().judgeIni("php_ini_read", `C:\phpv\8.5\php.ini`, phpexec.LoadedIni{File: tc.file})

			if got.Message.Key != "doctor.php_ini_read_other" {
				t.Fatalf("php_ini_read for the file %s = %+v, want the problem of another php.ini", tc.file, got)
			}

			if diff := cmp.Diff(tc.hint, got.Hint); diff != "" {
				t.Errorf("the hint for the file %s with %v (-want +got):\n%s", tc.file, tc.environ, diff)
			}
		})
	}
}

func TestPHPIniRead_IsOkWhenThePHPIniScanDirNamesAFolderWithNoIniFile(t *testing.T) {
	t.Parallel()

	scan := t.TempDir()
	writeFile(t, scan, "notes.txt")

	f := newFixture(t)
	own := readyFake(t, f)

	want := Result{ID: "php_ini_read", Status: StatusOK, Message: Text{Key: "doctor.php_ini_read_ok", Args: []any{own}}}
	if diff := cmp.Diff(want, iniRead(t, f.withEnviron("PHP_INI_SCAN_DIR="+scan)), ignoringTheScreen()); diff != "" {
		t.Errorf("php_ini_read with PHP_INI_SCAN_DIR at a folder with no .ini file (-want +got):\n%s", diff)
	}
}
