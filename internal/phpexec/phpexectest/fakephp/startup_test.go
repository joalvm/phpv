package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// checkFlags are the flags of the startup check of Writing safely, step 4.
func checkFlags() []string {
	return []string{"-d", "display_startup_errors=1", "-d", "display_errors=stderr", "-d", "error_reporting=-1", "-d", "log_errors=0"}
}

// extDir returns a new extension folder that holds a file for each name,
// like php_curl.dll.
func extDir(t *testing.T, names ...string) string {
	t.Helper()

	dir := t.TempDir()
	writeDLLs(t, dir, names...)

	return dir
}

// writeDLLs writes a file for each name into dir, which it creates.
func writeDLLs(t *testing.T, dir string, names ...string) {
	t.Helper()

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("create %s: %v", dir, err)
	}

	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("a fake DLL"), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}

// unableToLoad returns PHP's startup message for an extension= whose DLL
// is missing from dir.
func unableToLoad(dir, name string) string {
	return "PHP Startup: Unable to load dynamic library '" + name + "' (tried: " + tried(dir, name) + ")"
}

// tried returns the two paths PHP tries for the DLL of name in dir, each
// with the message Windows gives it.
func tried(dir, name string) string {
	sep := string(os.PathSeparator)

	return dir + sep + name + " (The specified module could not be found), " +
		dir + sep + "php_" + name + ".dll (The specified module could not be found)"
}

func TestRun_ModulesListTheExtensionsWhoseDLLsExist(t *testing.T) {
	t.Parallel()

	dir := extDir(t, "php_curl.dll", "php_mbstring.dll", "php_xdebug.dll")
	ini := writeIni(t,
		`extension_dir = "`+dir+`"`,
		"extension=curl",
		"extension=php_mbstring.dll",
		"zend_extension=xdebug",
	)

	stdout, stderr, code := php(t, "", "-c", ini, "-m")

	want := "[PHP Modules]\nbcmath\ncalendar\nCore\nctype\ncurl\ndate\ndom\nfilter\nhash\niconv\njson\nlexbor\nlibxml\n" +
		"mbstring\nmysqlnd\npcre\nPDO\nPhar\nrandom\nreadline\nReflection\nsession\nSimpleXML\nSPL\nstandard\ntokenizer\n" +
		"uri\nxdebug\nxml\nxmlreader\nxmlwriter\nZend OPcache\nzlib\n\n[Zend Modules]\nxdebug\nZend OPcache\n\n"
	if diff := cmp.Diff(want, stdout); diff != "" || stderr != "" || code != 0 {
		t.Errorf("php -c %s -m stderr %q, exit %d, stdout (-want +got):\n%s", ini, stderr, code, diff)
	}
}

func TestRun_StartupWarningGoesWherePHPsRulesSendIt(t *testing.T) {
	t.Parallel()

	dir := extDir(t)
	ini := writeIni(t, "extension_dir = "+dir, "extension=gd")
	display := "Warning: " + unableToLoad(dir, "gd") + " in Unknown on line 0\n"
	logged := "PHP Warning:  " + unableToLoad(dir, "gd") + " in Unknown on line 0\n"

	tests := []struct {
		name   string
		flags  []string
		stdout string
		stderr string
	}{
		{name: "check_of_writing_safely", flags: checkFlags(), stdout: "1", stderr: display},
		{name: "defaults_display_on_stdout", stdout: "\n" + display + "1"},
		{name: "display_errors_off", flags: []string{"-d", "display_errors=0"}, stdout: "1"},
		{name: "display_errors_off_as_a_word", flags: []string{"-d", "display_errors=Off"}, stdout: "1"},
		{name: "display_errors_two_is_stderr", flags: []string{"-d", "display_errors=2"}, stdout: "1", stderr: display},
		{name: "display_errors_stdout", flags: []string{"-d", "display_errors=stdout"}, stdout: "\n" + display + "1"},
		{name: "log_errors_on", flags: append(checkFlags(), "-d", "log_errors=1"), stdout: "1", stderr: logged + display},
		{name: "log_errors_quoted_on", flags: append(checkFlags(), "-d", `log_errors="On"`), stdout: "1", stderr: logged + display},
		{name: "display_startup_errors_off", flags: []string{"-d", "display_startup_errors=0"}, stdout: "1", stderr: logged},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			args := append(append([]string{"-c", ini}, tc.flags...), "-r", "echo 1;")

			stdout, stderr, code := php(t, "", args...)
			if stdout != tc.stdout || stderr != tc.stderr || code != 0 {
				t.Errorf("php %q = %q, stderr %q, exit %d; want %q, stderr %q, exit 0", args, stdout, stderr, code, tc.stdout, tc.stderr)
			}
		})
	}
}

func TestRun_RelativeExtensionDirIsBesidePHP(t *testing.T) {
	t.Parallel()

	// Windows looks for a DLL by relative path in the folder of php.exe
	// first, whatever the current folder is.
	phpDir := t.TempDir()
	writeDLLs(t, filepath.Join(phpDir, "ext"), "php_curl.dll")
	ini := writeIni(t, `extension_dir = "ext"`, "extension=curl", "extension=gd")
	args := append(append([]string{"-c", ini}, checkFlags()...), "-m")

	var stdout, stderr strings.Builder

	code := run(args, process{dir: phpDir}, &stdout, &stderr)

	want := "Warning: " + unableToLoad("ext", "gd") + " in Unknown on line 0\n"
	if diff := cmp.Diff(want, stderr.String()); diff != "" || !strings.Contains(stdout.String(), "\ncurl\n") || code != 0 {
		t.Errorf("php %q in %s = %q, exit %d, want curl listed; stderr (-want +got):\n%s", args, phpDir, stdout.String(), code, diff)
	}
}

func TestRun_AFunctionThatTheIniDisablesEndsPHPWhenTheCodeCallsIt(t *testing.T) {
	t.Parallel()

	ini := writeIni(t, "disable_functions = exec, getcwd")

	tests := []struct {
		name string
		args []string
		code int
	}{
		{name: "the_code_calls_it", args: []string{"-c", ini, "-r", cwdCode}, code: 255},
		{name: "the_code_does_not_call_it", args: []string{"-c", ini, "-r", "echo 1;"}},
		{name: "a_flag_empties_the_list", args: []string{"-c", ini, "-d", "disable_functions=", "-r", cwdCode}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, stderr, code := php(t, "", tc.args...)
			if code != tc.code || strings.Contains(stderr, "Call to undefined function getcwd()") != (tc.code != 0) {
				t.Errorf("php %q = exit %d, stderr %q, want exit %d, with PHP's fatal error only for 255", tc.args, code, stderr, tc.code)
			}
		})
	}
}

func TestRun_StartupWarningsComeBeforeTheModules(t *testing.T) {
	t.Parallel()

	dir := extDir(t, "php_curl.dll")
	ini := writeIni(t, "extension_dir = "+dir+string(os.PathSeparator), "extension=curl", "extension=gd")

	stdout, _, code := php(t, "", "-c", ini, "-m")

	want := "\nWarning: PHP Startup: Unable to load dynamic library 'gd' (tried: " + dir + string(os.PathSeparator) + "gd (The specified module could not be found), " +
		dir + string(os.PathSeparator) + "php_gd.dll (The specified module could not be found)) in Unknown on line 0\n[PHP Modules]\n"
	if !strings.HasPrefix(stdout, want) || !strings.Contains(stdout, "\ncurl\n") || code != 0 {
		t.Errorf("php -c %s -m = %q, exit %d; want it to start with %q and list curl", ini, stdout, code, want)
	}
}

func TestRun_MissingZendExtension(t *testing.T) {
	t.Parallel()

	dir := extDir(t)
	ini := writeIni(t, "extension_dir = "+dir, "extension=gd", "zend_extension=xdebug")

	stdout, stderr, code := php(t, "", append(append([]string{"-c", ini}, checkFlags()...), "-r", "echo 1;")...)

	want := "Warning: Failed loading Zend extension 'xdebug' (tried: " + tried(dir, "xdebug") + ") in Unknown on line 0\n" +
		"Warning: " + unableToLoad(dir, "gd") + " in Unknown on line 0\n"
	if diff := cmp.Diff(want, stderr); diff != "" || stdout != "1" || code != 0 {
		t.Errorf("php -c %s = %q, exit %d, stderr (-want +got):\n%s", ini, stdout, code, diff)
	}
}

func TestRun_ForcedStartupErrorAndDeprecation(t *testing.T) {
	t.Parallel()

	ini := writeIni(t,
		`phpv_test.startup_error = "a broken setting"`,
		`phpv_test.deprecated = "PHP Startup: Directive 'x' is deprecated"`,
	)

	tests := []struct {
		name   string
		flags  []string
		stdout string
		stderr string
	}{
		{
			name:   "check_of_writing_safely",
			flags:  checkFlags(),
			stdout: "1",
			stderr: "Warning: PHP Startup: a broken setting in Unknown on line 0\n" +
				"Deprecated: PHP Startup: Directive 'x' is deprecated in Unknown on line 0\n",
		},
		{
			name:   "log_only",
			flags:  []string{"-d", "display_startup_errors=0"},
			stdout: "1",
			stderr: "PHP Warning:  PHP Startup: a broken setting in Unknown on line 0\n" +
				"PHP Deprecated:  PHP Startup: Directive 'x' is deprecated in Unknown on line 0\n",
		},
		{
			name: "defaults_display_on_stdout",
			stdout: "\nWarning: PHP Startup: a broken setting in Unknown on line 0\n" +
				"\nDeprecated: PHP Startup: Directive 'x' is deprecated in Unknown on line 0\n1",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			args := append(append([]string{"-c", ini}, tc.flags...), "-r", "echo 1;")

			stdout, stderr, code := php(t, "", args...)
			if stdout != tc.stdout || stderr != tc.stderr || code != 0 {
				t.Errorf("php %q = %q, stderr %q, exit %d; want %q, stderr %q, exit 0", args, stdout, stderr, code, tc.stdout, tc.stderr)
			}
		})
	}
}

func TestRun_ForcedTextsTakeTheirLastValue(t *testing.T) {
	t.Parallel()

	ini := writeIni(t, "phpv_test.startup_error = first", "phpv_test.deprecated = off")

	args := append(append([]string{"-c", ini}, checkFlags()...), "-d", "phpv_test.startup_error=second", "-r", "echo 1;")

	_, stderr, _ := php(t, "", args...)
	if want := "Warning: PHP Startup: second in Unknown on line 0\n"; stderr != want {
		t.Errorf("php %q stderr = %q, want %q: the last value wins, and an empty text raises nothing", args, stderr, want)
	}
}

func TestRun_ModulesListTheOnesThatAFileBesideThePHPBuildsIn(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, builtInFile), []byte("redis\n\nZend Foo\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", builtInFile, err)
	}

	var stdout, stderr strings.Builder

	code := run([]string{"-n", "-m"}, process{dir: dir}, &stdout, &stderr)

	if code != 0 || stderr.String() != "" {
		t.Fatalf("php -n -m = exit %d, stderr %q, want exit 0 and nothing on stderr", code, stderr.String())
	}

	for _, line := range []string{"\nredis\n", "\nZend Foo\n", "\nCore\n"} {
		if !strings.Contains(stdout.String(), line) {
			t.Errorf("php -n -m = %q, want it to list %q", stdout.String(), strings.TrimSpace(line))
		}
	}

	if strings.Contains(stdout.String(), "\n\n\n") {
		t.Errorf("php -n -m = %q, want no blank line for the blank line of the file", stdout.String())
	}
}

func TestRun_ModulesLeaveOutTheOnesThatAFileBesideThePHPLacks(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// The file names a module that the build has, one that it has not, and
	// one that the built-in file adds: only the first leaves the list.
	if err := os.WriteFile(filepath.Join(dir, leftOutFile), []byte("Zend OPcache\n\nNot A Module\nredis\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", leftOutFile, err)
	}

	if err := os.WriteFile(filepath.Join(dir, builtInFile), []byte("redis\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", builtInFile, err)
	}

	var stdout, stderr strings.Builder

	code := run([]string{"-n", "-m"}, process{dir: dir}, &stdout, &stderr)

	if code != 0 || stderr.String() != "" {
		t.Fatalf("php -n -m = exit %d, stderr %q, want exit 0 and nothing on stderr", code, stderr.String())
	}

	if strings.Contains(stdout.String(), "OPcache") {
		t.Errorf("php -n -m = %q, want it without Zend OPcache, in either list", stdout.String())
	}

	for _, line := range []string{"\nCore\n", "\nzlib\n", "\nredis\n"} {
		if !strings.Contains(stdout.String(), line) {
			t.Errorf("php -n -m = %q, want it to list %q", stdout.String(), strings.TrimSpace(line))
		}
	}
}

func TestRun_AZendExtensionOfTheIniReplacesTheModuleThatTheBuildLeftOut(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, leftOutFile), []byte("Zend OPcache\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", leftOutFile, err)
	}

	if err := os.WriteFile(filepath.Join(dir, "php_opcache.dll"), nil, 0o600); err != nil {
		t.Fatalf("write php_opcache.dll: %v", err)
	}

	ini := writeIni(t, "extension_dir = "+dir, "zend_extension = opcache")

	var stdout, stderr strings.Builder

	code := run([]string{"-c", ini, "-m"}, process{dir: dir}, &stdout, &stderr)
	if code != 0 || stderr.String() != "" {
		t.Fatalf("php -c php.ini -m = exit %d, stderr %q, want exit 0 and nothing on stderr", code, stderr.String())
	}

	if want := "\n[Zend Modules]\nopcache\n"; !strings.Contains(stdout.String(), want) {
		t.Errorf("php -c php.ini -m with zend_extension = opcache = %q, want it to end with %q", stdout.String(), want)
	}
}

func TestRun_AFileBesideThePHPNamesTheExtensionsThatFailToLoadThoughTheirDLLExists(t *testing.T) {
	t.Parallel()

	// A DLL fails to load when one that it needs is missing, though its own
	// file is there.
	phpDir := t.TempDir()
	writeDLLs(t, filepath.Join(phpDir, "ext"), "php_curl.dll", "php_gd.dll", "php_xdebug.dll")

	if err := os.WriteFile(filepath.Join(phpDir, cannotLoadFile), []byte("gd\n\nxdebug\nredis\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", cannotLoadFile, err)
	}

	ini := writeIni(t, `extension_dir = "ext"`, "extension=curl", "extension=php_gd.dll", "zend_extension=xdebug")
	args := append(append([]string{"-c", ini}, checkFlags()...), "-m")

	var stdout, stderr strings.Builder

	code := run(args, process{dir: phpDir}, &stdout, &stderr)

	want := "Warning: Failed loading Zend extension 'xdebug' (tried: " + tried("ext", "xdebug") + ") in Unknown on line 0\n" +
		"Warning: " + unableToLoad("ext", "php_gd.dll") + " in Unknown on line 0\n"
	if diff := cmp.Diff(want, stderr.String()); diff != "" || code != 0 {
		t.Errorf("php %q in %s = exit %d, stderr (-want +got):\n%s", args, phpDir, code, diff)
	}

	for _, module := range []string{"\ngd\n", "\nxdebug\n"} {
		if strings.Contains(stdout.String(), module) {
			t.Errorf("php %q lists %q = %q, want a module that failed to load left out", args, strings.TrimSpace(module), stdout.String())
		}
	}

	if !strings.Contains(stdout.String(), "\ncurl\n") {
		t.Errorf("php %q = %q, want curl listed: its DLL loads", args, stdout.String())
	}
}
