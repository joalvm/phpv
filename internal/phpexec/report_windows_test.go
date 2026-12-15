package phpexec

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/sys/windows"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// vcRuntimeMissing is the exit code of a process that Windows could not
// start because a DLL was not found, 0xC0000135. Linux and macOS cut an exit
// code to 8 bits, so only Windows tests it.
const vcRuntimeMissing = 3221225781

// codePageWesternEurope is the ANSI code page of Windows in Western Europe
// and the Americas, the one whose bytes the test below writes.
const codePageWesternEurope = 1252

func TestPHP_ReportKeepsTheWholeExitCodeOfAPHPThatWindowsCouldNotStart(t *testing.T) {
	t.Parallel()

	php, dir := placeFake(t)
	phpexectest.Refuse(t, dir, vcRuntimeMissing)

	_, err := php.Report(t.Context())

	startup, ok := errors.AsType[*StartupError](err)
	if !ok || startup.ExitCode != vcRuntimeMissing || len(startup.Lines) != 0 {
		t.Errorf("Report of a PHP that exits with %d = %v; want a *StartupError with that code and no line", vcRuntimeMissing, err)
	}
}

// TestParseReport_ReadsEachLineInItsOwnEncoding writes what PHP 8.5.13 printed
// for a PHPV_HOME with an ñ in its path, on 2026-12-15: the files that PHP
// names come in the ANSI code page, and the value of PHP_INI_SCAN_DIR, which
// getenv returns as UTF-8, comes in UTF-8. One decode of the whole output
// would garble the one or the other.
func TestParseReport_ReadsEachLineInItsOwnEncoding(t *testing.T) {
	t.Parallel()

	if windows.GetACP() != codePageWesternEurope {
		t.Skipf("the ANSI code page of this machine is %d, and this test writes bytes of %d", windows.GetACP(), codePageWesternEurope)
	}

	stdout := "ini:C:\\phpv \xf1and\xfa\\php.ini\r\n" +
		"scan:C:\\scan \xc3\xb1, x\r\n" +
		"parsed:C:\\scan \xf1, x\\10-a.ini\r\n" +
		"module:Core\r\n"
	stderr := "Warning: PHP Startup: Unable to load dynamic library 'php_x.dll' (tried: C:\\phpv \xf1\\ext\\php_x.dll) in Unknown on line 0\r\n"

	want := Report{
		Ini: LoadedIni{
			File:       `C:\phpv ñandú\php.ini`,
			ScanDir:    `C:\scan ñ, x`,
			Additional: []string{`C:\scan ñ, x\10-a.ini`},
		},
		Modules:  []string{"Core"},
		Problems: []string{`Warning: PHP Startup: Unable to load dynamic library 'php_x.dll' (tried: C:\phpv ñ\ext\php_x.dll) in Unknown on line 0`},
	}

	got, err := parseReport(stdout, stderr)
	if err != nil {
		t.Fatalf("parseReport of the output of a PHP in a folder with an ñ: %v", err)
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("parseReport of the output of a PHP in a folder with an ñ (-want +got):\n%s", diff)
	}
}
