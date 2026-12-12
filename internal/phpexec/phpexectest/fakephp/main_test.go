package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// settingsCode is the code phpv runs to read the settings of a PHP.
const settingsCode = "echo json_encode(ini_get_all(null, false));"

// php runs the fake in this process, as php.exe runs with args, from a
// folder of its own with no ext folder, and with PHP_INI_SCAN_DIR set to
// scanDir, and returns what it printed on stdout and on stderr, and its
// exit code.
func php(t *testing.T, scanDir string, args ...string) (string, string, int) {
	t.Helper()

	var stdout, stderr strings.Builder

	code := run(args, process{dir: t.TempDir(), scanDir: scanDir}, &stdout, &stderr)

	return stdout.String(), stderr.String(), code
}

// writeIni writes lines into a new php.ini and returns its path.
func writeIni(t *testing.T, lines ...string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "php.ini")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	return path
}

// settings runs the fake with args and the code phpv reads settings with,
// and decodes the JSON it prints, null as nil.
func settings(t *testing.T, scanDir string, args ...string) map[string]*string {
	t.Helper()

	stdout, stderr, code := php(t, scanDir, append(args, "-r", settingsCode)...)
	if code != 0 {
		t.Fatalf("php %q exit %d, stderr %q; want exit 0", args, code, stderr)
	}

	var got map[string]*string
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("php %q printed %q: not the JSON of the settings: %v", args, stdout, err)
	}

	return got
}

// text returns the value of a setting as phpv reads it: null as "null".
func text(value *string) string {
	if value == nil {
		return "null"
	}

	return *value
}

func TestRun_ModulesWithoutIniAreThoseOfPHP85(t *testing.T) {
	t.Parallel()

	stdout, stderr, code := php(t, "", "-n", "-m")

	want := "[PHP Modules]\nbcmath\ncalendar\nCore\nctype\ndate\ndom\nfilter\nhash\niconv\njson\nlexbor\nlibxml\n" +
		"mysqlnd\npcre\nPDO\nPhar\nrandom\nreadline\nReflection\nsession\nSimpleXML\nSPL\nstandard\ntokenizer\n" +
		"uri\nxml\nxmlreader\nxmlwriter\nZend OPcache\nzlib\n\n[Zend Modules]\nZend OPcache\n\n"
	if diff := cmp.Diff(want, stdout); diff != "" || stderr != "" || code != 0 {
		t.Errorf("php -n -m stderr %q, exit %d, stdout (-want +got):\n%s", stderr, code, diff)
	}
}

func TestRun_EchoOnePrintsOne(t *testing.T) {
	t.Parallel()

	stdout, stderr, code := php(t, "", "-n", "-r", "echo 1;")
	if stdout != "1" || stderr != "" || code != 0 {
		t.Errorf(`php -n -r "echo 1;" = %q, stderr %q, exit %d; want "1", no stderr, exit 0`, stdout, stderr, code)
	}
}

func TestRun_GetcwdPrintsTheFolderTheProcessStartedIn(t *testing.T) {
	t.Parallel()

	start := t.TempDir()

	var stdout, stderr strings.Builder

	code := run([]string{"-n", "-r", "echo getcwd();"}, process{dir: t.TempDir(), cwd: start}, &stdout, &stderr)
	if stdout.String() != start || stderr.String() != "" || code != 0 {
		t.Errorf(`php -n -r "echo getcwd();" = %q, stderr %q, exit %d; want %q, no stderr, exit 0`, stdout.String(), stderr.String(), code, start)
	}
}

func TestRun_SettingsWithoutIniAreThoseOfPHP85(t *testing.T) {
	t.Parallel()

	got := settings(t, "", "-n")

	want := map[string]string{
		"extension_dir":          `C:\php\ext`,
		"display_errors":         "1",
		"display_startup_errors": "1",
		"log_errors":             "0",
		"memory_limit":           "128M",
		"error_reporting":        "null",
		"error_log":              "null",
		"date.timezone":          "UTC",
	}

	for name, value := range want {
		if text(got[name]) != value {
			t.Errorf("php -n setting %s = %s, want %s", name, text(got[name]), value)
		}
	}
}

func TestRun_SettingsTakeTheIniThenTheOverrides(t *testing.T) {
	t.Parallel()

	ini := writeIni(t,
		"memory_limit = 256M",
		`date.timezone = "Europe/Madrid"`,
		"display_errors = Off",
		"phpv_unknown.directive = 1",
		"extension_dir = ext",
	)

	got := settings(t, "", "-c", ini, "-d", "memory_limit=512M", "-d", "display_startup_errors=0")

	want := map[string]string{
		"memory_limit":           "512M",
		"date.timezone":          "Europe/Madrid",
		"display_errors":         "",
		"display_startup_errors": "0",
		"extension_dir":          "ext",
		"error_log":              "null",
	}

	for name, value := range want {
		if text(got[name]) != value {
			t.Errorf("php -c %s setting %s = %s, want %s", ini, name, text(got[name]), value)
		}
	}

	for _, name := range []string{"phpv_unknown.directive", "extension"} {
		if value, listed := got[name]; listed {
			t.Errorf("php -c %s lists %s = %s, want no directive PHP does not know", ini, name, text(value))
		}
	}
}

func TestRun_SettingsOfAModuleAppearOnlyWhenPHPLoadsIt(t *testing.T) {
	t.Parallel()

	dir := extDir(t, "php_gd.dll")
	ini := writeIni(t, "extension_dir = "+dir, "extension = gd")

	if value, listed := settings(t, "", "-n")["gd.jpeg_ignore_warning"]; listed {
		t.Errorf("php -n lists gd.jpeg_ignore_warning = %s, want it unlisted while gd is not loaded", text(value))
	}

	got := settings(t, "", "-c", ini)

	if value, listed := got["gd.jpeg_ignore_warning"]; !listed || text(value) != "1" {
		t.Errorf("php -c %s setting gd.jpeg_ignore_warning = %s, listed %v; want 1 once gd is loaded", ini, text(value), listed)
	}
}

func TestRun_BadUsage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		code int
	}{
		{name: "unknown_option", args: []string{"-n", "-x", "-m"}, code: 1},
		{name: "option_without_its_value", args: []string{"-n", "-m", "-c"}, code: 1},
		{name: "neither_modules_nor_code", args: []string{"-n"}, code: 1},
		{name: "both_modules_and_code", args: []string{"-n", "-m", "-r", "echo 1;"}, code: 1},
		{name: "both_modules_and_the_files_it_reads", args: []string{"-n", "-m", "--ini"}, code: 1},
		{name: "code_the_fake_does_not_answer", args: []string{"-n", "-r", "phpinfo();"}, code: 255},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			stdout, stderr, code := php(t, "", tc.args...)
			if code != tc.code || stdout != "" || !strings.HasPrefix(stderr, "fakephp: ") {
				t.Errorf("php %q = %q, stderr %q, exit %d; want no output, a fakephp error, exit %d", tc.args, stdout, stderr, code, tc.code)
			}
		})
	}
}

// broken is a stream that fails every write.
type broken struct{}

func (broken) Write([]byte) (int, error) {
	return 0, errors.New("the stream is closed")
}

func TestRun_ExitsWithOneWhenAStreamFails(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	if code := run([]string{"-n", "-r", "echo 1;"}, process{}, broken{}, &out); code != 1 {
		t.Errorf("run with a broken stdout = exit %d, want 1", code)
	}

	if code := run([]string{"-n", "-r", "echo 1;"}, process{}, &out, broken{}); code != 1 {
		t.Errorf("run with a broken stderr = exit %d, want 1", code)
	}
}
