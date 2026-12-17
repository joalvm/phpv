//go:build e2e && windows

// The real end-to-end tests of phpv doctor run it against a real PHP that
// phpv installed, like those of e2e_real_test.go, and run in e2e-real.yml
// with them:
//
//	go test -tags e2e -count=1 -run '^TestRealPHP_Doctor' ./internal/app

package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/phpexec"
)

// doctorCheck is one check of the document of phpv doctor --json.
type doctorCheck struct {
	ID      string   `json:"id"`
	Status  string   `json:"status"`
	Message string   `json:"message"`
	Hint    string   `json:"hint"`
	Items   []string `json:"items"`
}

// doctorChecks runs phpv doctor --json, fails the test unless it exits with
// code and prints a document and nothing on stderr, and returns its checks
// by id.
func doctorChecks(t *testing.T, phpv func(args ...string) run, code int) map[string]doctorCheck {
	t.Helper()

	got := phpv("doctor", "--json")

	var document struct {
		Checks []doctorCheck `json:"checks"`
	}

	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || got.code != code || got.stderr != "" {
		t.Fatalf("phpv doctor --json = exit %d, stdout %q, stderr %q, want exit %d, a JSON document and nothing on stderr: %v",
			got.code, got.stdout, got.stderr, code, err)
	}

	checks := map[string]doctorCheck{}
	for _, check := range document.Checks {
		checks[check.ID] = check
	}

	return checks
}

// TestRealPHP_DoctorFindsTheFilesThatTheRealPHPReadsAndTheEditsOfAPhpIni does
// not call t.Parallel: it installs a real PHP, so it shares the folder of
// cached zips with the other real tests, and it sets the environment
// variables that the PHP reads, which only a test that runs alone may do.
func TestRealPHP_DoctorFindsTheFilesThatTheRealPHPReadsAndTheEditsOfAPhpIni(t *testing.T) {
	// No php.ini or folder of .ini files comes from this machine.
	t.Setenv("PHPRC", "")
	t.Setenv("PHP_INI_SCAN_DIR", "")

	root := filepath.Join(t.TempDir(), "phpv ñandú")
	writeRealLayer(t, root)

	phpv := realPHPV(t, root, startZipCache(t))
	patch := installReal(t, phpv, root, "8.5", true)
	ini := filepath.Join(root, "versions", "8.5", "php.ini")

	// The php.ini that phpv wrote is the one that the real PHP reads, which
	// it names by the current junction.
	checks := doctorChecks(t, phpv, 0)
	if got := checks["php_ini_read"]; got.Status != "ok" || !strings.Contains(got.Message, ini) {
		t.Errorf("php_ini_read with PHP %s and no PHPRC = %+v, want ok and the php.ini %s", patch, got, ini)
	}

	if got := checks["php_ini_edited"]; got.Status != "ok" {
		t.Errorf("php_ini_edited right after phpv install = %+v, want ok", got)
	}

	assertDoctorFindsAnotherPhpIni(t, phpv)
	assertDoctorFindsAPhpCliIni(t, phpv, filepath.Dir(ini))
	assertDoctorFindsAHandEdit(t, phpv, ini)
}

// assertDoctorFindsAnotherPhpIni sets PHPRC to a folder with a php.ini, and
// fails the test unless phpv doctor reports that the real PHP reads it, with
// PHPRC and its value in the hint.
func assertDoctorFindsAnotherPhpIni(t *testing.T, phpv func(args ...string) run) {
	t.Helper()

	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "php.ini"), []byte("memory_limit = 77M\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PHPRC", other)

	read := doctorChecks(t, phpv, 1)["php_ini_read"]

	if read.Status != "problem" || !strings.Contains(read.Message, filepath.Join(other, "php.ini")) || !strings.Contains(read.Hint, "PHPRC") ||
		!strings.Contains(read.Hint, other) || len(read.Items) != 1 {
		t.Errorf("php_ini_read with PHPRC at %s = %+v, want a problem that names that php.ini, and PHPRC and its value in the hint", other, read)
	}
}

// assertDoctorFindsAPhpCliIni writes a php-cli.ini beside the php.exe in
// dir, and fails the test unless phpv doctor reports that the real PHP reads
// it in place of the php.ini of phpv, with the hint about a php-cli.ini. It
// removes the file after.
func assertDoctorFindsAPhpCliIni(t *testing.T, phpv func(args ...string) run, dir string) {
	t.Helper()

	t.Setenv("PHPRC", "")

	cli := filepath.Join(dir, "php-cli.ini")
	if err := os.WriteFile(cli, []byte("memory_limit = 88M\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	read := doctorChecks(t, phpv, 1)["php_ini_read"]

	if err := os.Remove(cli); err != nil {
		t.Fatal(err)
	}

	if read.Status != "problem" || len(read.Items) != 1 || !strings.EqualFold(filepath.Base(read.Items[0]), "php-cli.ini") ||
		!strings.Contains(read.Message, read.Items[0]) || !strings.Contains(read.Hint, "php-cli.ini") {
		t.Errorf("php_ini_read with a php-cli.ini beside php.exe = %+v, want a problem that names that file, with php-cli.ini in the hint", read)
	}
}

// assertDoctorFindsAHandEdit edits the php.ini at ini by hand, with PHP
// reading it again, and fails the test unless phpv doctor reports the edit
// and still finds that PHP reads the php.ini of phpv. The edit takes away
// the functions that tell phpv what PHP reads and its settings, as a hardened
// php.ini may, and phpv still reads those settings, the ones that PHP's CLI
// gives itself over the php.ini included.
func assertDoctorFindsAHandEdit(t *testing.T, phpv func(args ...string) run, ini string) {
	t.Helper()

	t.Setenv("PHPRC", "")

	const disabled = "getenv,php_ini_loaded_file,ini_get_all,json_encode,parse_ini_file"

	if err := os.WriteFile(ini, []byte(readText(t, ini)+"memory_limit = 333M\nmax_execution_time = 333\ndisable_functions = "+disabled+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	settings, err := phpexec.New(filepath.Join(filepath.Dir(ini), "php.exe")).Settings(t.Context(), ini)
	if err != nil {
		t.Errorf("the settings of %s: %v", ini, err)
	}

	for name, want := range map[string]string{"memory_limit": "333M", "max_execution_time": "333", "disable_functions": disabled} {
		if settings[name] != want {
			t.Errorf("the settings of %s: %s = %q, want %q", ini, name, settings[name], want)
		}
	}

	checks := doctorChecks(t, phpv, 1)
	edited := checks["php_ini_edited"]

	if edited.Status != "problem" || !strings.Contains(edited.Message, "8.5") || !strings.Contains(edited.Hint, "phpv ini import") ||
		!strings.Contains(edited.Hint, "--force") {
		t.Errorf("php_ini_edited after a hand edit = %+v, want a problem that names 8.5, phpv ini import and --force", edited)
	}

	if got := checks["php_ini_read"]; got.Status != "ok" {
		t.Errorf("php_ini_read after a hand edit and no PHPRC = %+v, want ok: the php.ini is still the one of phpv", got)
	}
}

// TestRealPHP_DoctorSplitsTheProjectExtensionsBetweenPhpvSyncAndPECL does
// not call t.Parallel, for the reason of the test above.
func TestRealPHP_DoctorSplitsTheProjectExtensionsBetweenPhpvSyncAndPECL(t *testing.T) {
	t.Setenv("PHPRC", "")
	t.Setenv("PHP_INI_SCAN_DIR", "")

	root := filepath.Join(t.TempDir(), "phpv ñandú")
	project := t.TempDir()

	// A global layer that turns on only curl leaves mbstring off in PHP 8.5.
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, "config", "global.toml"), []byte("[extensions]\ncurl = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	manifest := `{"require": {"php": "^8.2", "ext-json": "*", "ext-mbstring": "*", "ext-redis": "*"}}`
	if err := os.WriteFile(filepath.Join(project, "composer.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}

	phpv := realPHPVIn(t, root, startZipCache(t), project)
	installReal(t, phpv, root, "8.5", true)

	assertDoctorSplitsTheExtensions(t, phpv)

	if sync := phpv("sync"); sync.code != 0 {
		t.Fatalf("phpv sync = %+v, want exit 0", sync)
	}

	assertDoctorLeavesOnlyRedis(t, phpv)
}

// assertDoctorSplitsTheExtensions fails the test unless phpv doctor names
// mbstring, which the real PHP does not load and has a DLL for, and redis,
// which no build has, in one problem with the way to fix each.
func assertDoctorSplitsTheExtensions(t *testing.T, phpv func(args ...string) run) {
	t.Helper()

	// json is built in, mbstring has its DLL in ext, and no build has redis.
	got := doctorChecks(t, phpv, 1)["project_extensions"]

	wantMessage := "PHP 8.5 does not load these extensions of the project: mbstring; and it has no DLL for these: redis"
	if got.Status != "problem" || got.Message != wantMessage || !strings.Contains(got.Hint, "phpv sync") || !strings.Contains(got.Hint, "PECL") ||
		!slices.Equal(got.Items, []string{"mbstring", "redis"}) {
		t.Errorf("project_extensions of a project that requires mbstring and redis, with mbstring off = %+v, want the problem %q, with mbstring and redis as items and phpv sync and PECL in the hint", got, wantMessage)
	}
}

// assertDoctorLeavesOnlyRedis fails the test unless phpv doctor names only
// redis, which needs PECL, as the extension that PHP does not load.
func assertDoctorLeavesOnlyRedis(t *testing.T, phpv func(args ...string) run) {
	t.Helper()

	got := doctorChecks(t, phpv, 1)["project_extensions"]

	wantMessage := "PHP 8.5 has no DLL for these extensions of the project: redis"
	if got.Status != "problem" || got.Message != wantMessage || !strings.Contains(got.Hint, "PECL") || !slices.Equal(got.Items, []string{"redis"}) {
		t.Errorf("project_extensions after phpv sync = %+v, want only redis left: the problem %q, with PECL in the hint", got, wantMessage)
	}
}

// TestRealPHP_DoctorGivesTheLineOfAnExtensionThatThePHPFailsToLoad does not
// call t.Parallel, for the reason of the test above.
func TestRealPHP_DoctorGivesTheLineOfAnExtensionThatThePHPFailsToLoad(t *testing.T) {
	t.Setenv("PHPRC", "")
	t.Setenv("PHP_INI_SCAN_DIR", "")

	root := filepath.Join(t.TempDir(), "phpv ñandú")
	project := t.TempDir()

	manifest := `{"require": {"ext-json": "*", "ext-pdo_firebird": "*", "ext-redis": "*"}}`
	if err := os.WriteFile(filepath.Join(project, "composer.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}

	phpv := realPHPVIn(t, root, startZipCache(t), project)
	installReal(t, phpv, root, "8.5", true)

	// phpv refuses to write a php.ini that PHP fails to start with, so the
	// line goes in by hand. The DLL of pdo_firebird is in ext, and it needs
	// fbclient.dll, which no build holds.
	ini := filepath.Join(root, "versions", "8.5", "php.ini")
	original := readText(t, ini)

	if err := os.WriteFile(ini, []byte(original+"extension=php_pdo_firebird.dll\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got := doctorChecks(t, phpv, 1)["project_extensions"]

	if len(got.Items) != 1 || !strings.Contains(got.Items[0], "Unable to load dynamic library 'php_pdo_firebird.dll'") {
		t.Fatalf("project_extensions with pdo_firebird on and no fbclient.dll = %+v, want the line of PHP as its only item", got)
	}

	wantMessage := "PHP 8.5 fails to load these extensions of the project: pdo_firebird. PHP says: " + got.Items[0]
	if got.Status != "problem" || got.Message != wantMessage || !strings.Contains(got.Hint, "phpv ext disable") {
		t.Errorf("project_extensions with pdo_firebird on and no fbclient.dll = %+v, want the problem %q, and phpv ext disable in the hint", got, wantMessage)
	}

	// With the line gone, the other extensions show: pdo_firebird has its DLL,
	// and redis has none.
	if err := os.WriteFile(ini, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}

	wantAfter := "PHP 8.5 does not load these extensions of the project: pdo_firebird; and it has no DLL for these: redis"
	if after := doctorChecks(t, phpv, 1)["project_extensions"]; after.Message != wantAfter {
		t.Errorf("project_extensions with the line of pdo_firebird gone = %+v, want the message %q", after, wantAfter)
	}
}
