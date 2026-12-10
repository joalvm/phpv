package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// syntaxError returns the line PHP prints for a line of an ini file that
// its parser rejects.
func syntaxError(token, file string, line int) string {
	return "PHP:  syntax error, unexpected '" + token + "' in " + file + " on line " + strconv.Itoa(line) + "\n"
}

func TestRun_SyntaxErrorDropsTheRestOfTheFile(t *testing.T) {
	t.Parallel()

	ini := writeIni(t, "memory_limit = 64M", "error_log = a b)", "date.timezone = Europe/Madrid")

	stdout, stderr, code := php(t, "", "-c", ini, "-r", settingsCode)

	if want := syntaxError(")", ini, 2); stderr != want || code != 0 {
		t.Fatalf("php -c %s stderr %q, exit %d; want %q, exit 0 (stdout %q)", ini, stderr, code, want, stdout)
	}

	got := settings(t, "", "-c", ini)

	want := map[string]string{"memory_limit": "64M", "error_log": "a b", "date.timezone": "UTC"}
	for name, value := range want {
		if text(got[name]) != value {
			t.Errorf("php -c %s %s = %s, want %s: the lines above the error and the value before it stay, the rest goes",
				ini, name, text(got[name]), value)
		}
	}
}

func TestRun_OverrideSyntaxErrorDropsTheLaterOverrides(t *testing.T) {
	t.Parallel()

	args := []string{"-n", "-d", "memory_limit=64M", "-d", "error_log=a)", "-d", "precision=10"}

	stdout, stderr, code := php(t, "", append(args, "-r", settingsCode)...)
	if want := syntaxError(")", "Unknown", 7); stderr != want || code != 0 {
		t.Fatalf("php %q stderr %q, exit %d; want %q, exit 0 (stdout %q)", args, stderr, code, want, stdout)
	}

	got := settings(t, "", args...)

	want := map[string]string{"memory_limit": "64M", "error_log": "a", "precision": "14"}
	for name, value := range want {
		if text(got[name]) != value {
			t.Errorf("php %q %s = %s, want %s", args, name, text(got[name]), value)
		}
	}
}

func TestRun_OverrideThatStartsWithASignIsQuoted(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
	}{
		{name: "closing_parenthesis", value: ")"},
		{name: "semicolon", value: ";x"},
		{name: "minus_one", value: "-1"},
		{name: "absolute_path", value: "/var/log/php.log"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := settings(t, "", "-n", "-d", "error_log="+tc.value); text(got["error_log"]) != tc.value {
				t.Errorf("php -d error_log=%s reads %q, want %q", tc.value, text(got["error_log"]), tc.value)
			}
		})
	}
}

func TestRun_LinesPHPsParserRejects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		line  string
		token string
	}{
		{name: "closing_parenthesis_alone", line: "x = )", token: ")"},
		{name: "one_closing_parenthesis_too_many", line: "error_reporting = (E_ALL))", token: ")"},
		{name: "closing_parenthesis_before_a_comment", line: "x = a) ; note", token: ")"},
		{name: "no_name", line: "= value", token: "="},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ini := writeIni(t, "; first line", tc.line)

			stdout, stderr, code := php(t, "", "-c", ini, "-r", "echo 1;")
			if want := syntaxError(tc.token, ini, 2); stderr != want || stdout != "1" || code != 0 {
				t.Errorf("php -c %s with %q = %q, stderr %q, exit %d; want 1, stderr %q, exit 0", ini, tc.line, stdout, stderr, code, want)
			}
		})
	}
}

func TestRun_LinesPHPsParserTakes(t *testing.T) {
	t.Parallel()

	ini := writeIni(t,
		"[PHP]",
		"; a comment with ) in it",
		"",
		"a bare word",
		`x = "a ) in quotes"`,
		"x = 'a ) in single quotes'",
		"x = a ; a comment with )",
		"error_reporting = E_ALL & ~(E_NOTICE)",
		"\tmemory_limit = 96M\r",
	)

	stdout, stderr, code := php(t, "", "-c", ini, "-r", "echo 1;")
	if stdout != "1" || stderr != "" || code != 0 {
		t.Errorf("php -c %s = %q, stderr %q, exit %d; want 1, no stderr, exit 0", ini, stdout, stderr, code)
	}

	if got := settings(t, "", "-c", ini); text(got["memory_limit"]) != "96M" {
		t.Errorf("php -c %s memory_limit = %s, want 96M after the lines PHP takes", ini, text(got["memory_limit"]))
	}
}

func TestRun_ValuesReadAsPHPReadsThem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "on", value: "On", want: "1"},
		{name: "yes", value: "yes", want: "1"},
		{name: "true", value: "TRUE", want: "1"},
		{name: "off", value: "Off", want: ""},
		{name: "no", value: "no", want: ""},
		{name: "none", value: "none", want: ""},
		{name: "null", value: "null", want: ""},
		{name: "false", value: "false", want: ""},
		{name: "quoted_on", value: `"On"`, want: "On"},
		{name: "single_quoted", value: `'C:\php'`, want: `C:\php`},
		{name: "quoted_path_with_a_semicolon", value: `".;C:\php\includes"`, want: `.;C:\php\includes`},
		{name: "comment", value: "stderr ; where errors go", want: "stderr"},
		{name: "empty", value: "", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ini := writeIni(t, "error_log = "+tc.value)

			if got := settings(t, "", "-c", ini); text(got["error_log"]) != tc.want {
				t.Errorf("php with error_log = %s reads %q, want %q", tc.value, text(got["error_log"]), tc.want)
			}

			if got := settings(t, "", "-n", "-d", "error_log="+tc.value); text(got["error_log"]) != tc.want {
				t.Errorf("php -d error_log=%s reads %q, want %q", tc.value, text(got["error_log"]), tc.want)
			}
		})
	}
}

func TestRun_OverrideWithoutValueIsOne(t *testing.T) {
	t.Parallel()

	if got := settings(t, "", "-n", "-d", "error_log"); text(got["error_log"]) != "1" {
		t.Errorf("php -d error_log reads %q, want 1", text(got["error_log"]))
	}
}

func TestRun_NoIniIgnoresTheIniOfC(t *testing.T) {
	t.Parallel()

	ini := writeIni(t, "memory_limit = 64M", "x = )")

	stdout, stderr, code := php(t, "", "-n", "-c", ini, "-r", "echo 1;")
	if stdout != "1" || stderr != "" || code != 0 {
		t.Errorf("php -n -c %s = %q, stderr %q, exit %d; want 1, no stderr, exit 0", ini, stdout, stderr, code)
	}
}

func TestRun_IniThatCannotBeReadLeavesTheDefaults(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing.ini")

	if got := settings(t, "", "-c", missing); text(got["memory_limit"]) != "128M" {
		t.Errorf("php -c %s memory_limit = %s, want the default 128M", missing, text(got["memory_limit"]))
	}
}

// scanFolder writes each file of files, by name, into a new folder and
// returns its path.
func scanFolder(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()

	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	return dir
}

func TestRun_ScanDirIsReadAfterTheIniOfC(t *testing.T) {
	t.Parallel()

	first := scanFolder(t, map[string]string{
		"a.ini":     "memory_limit = 98M\n",
		"b.ini":     "memory_limit = 99M\nx = )\nmemory_limit = 1G\n",
		"c.txt":     "memory_limit = 2G\n",
		"later.ini": "date.timezone = Europe/Lisbon\n",
	})
	second := scanFolder(t, map[string]string{"d.ini": "error_log = second\n"})
	ini := writeIni(t, "memory_limit = 64M", "date.timezone = Europe/Madrid", "precision = 10")
	scan := first + string(os.PathListSeparator) + string(os.PathListSeparator) + second

	stdout, stderr, code := php(t, scan, "-c", ini, "-r", settingsCode)
	if want := syntaxError(")", filepath.Join(first, "b.ini"), 2); stderr != want || code != 0 {
		t.Fatalf("php -c %s with PHP_INI_SCAN_DIR stderr %q, exit %d; want %q, exit 0 (stdout %q)", ini, stderr, code, want, stdout)
	}

	got := settings(t, scan, "-c", ini, "-d", "precision=12")

	want := map[string]string{"memory_limit": "99M", "date.timezone": "Europe/Lisbon", "error_log": "second", "precision": "12"}
	for name, value := range want {
		if text(got[name]) != value {
			t.Errorf("php -c %s with PHP_INI_SCAN_DIR %s = %s, want %s", ini, name, text(got[name]), value)
		}
	}
}

func TestRun_ScanDirIsIgnoredWithoutIni(t *testing.T) {
	t.Parallel()

	scan := scanFolder(t, map[string]string{"broken.ini": "memory_limit = 99M\nx = )\n"})

	stdout, stderr, code := php(t, scan, "-n", "-r", "echo 1;")
	if stdout != "1" || stderr != "" || code != 0 {
		t.Errorf("php -n with PHP_INI_SCAN_DIR = %q, stderr %q, exit %d; want 1, no stderr, exit 0", stdout, stderr, code)
	}

	if got := settings(t, scan, "-n"); text(got["memory_limit"]) != "128M" {
		t.Errorf("php -n with PHP_INI_SCAN_DIR memory_limit = %s, want the default 128M", text(got["memory_limit"]))
	}
}

func TestRun_SyntaxErrorNamesTheAbsolutePathOfTheIni(t *testing.T) {
	t.Parallel()

	ini := writeIni(t, "x = )")

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("read the working folder: %v", err)
	}

	relative, err := filepath.Rel(cwd, ini)
	if err != nil {
		t.Skipf("no relative path from the working folder to %s: %v", ini, err)
	}

	_, stderr, _ := php(t, "", "-c", relative, "-r", "echo 1;")
	if want := syntaxError(")", ini, 1); stderr != want {
		t.Errorf("php -c %s stderr = %q, want %q", relative, stderr, want)
	}
}
