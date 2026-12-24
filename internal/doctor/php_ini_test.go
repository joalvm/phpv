package doctor

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// generatedIni returns a php.ini as phpv writes it: the body, then the line
// that holds the SHA-256 of everything but that line.
func generatedIni(body string) string {
	sum := sha256.Sum256([]byte(body))

	return body + "; phpv-hash: " + hex.EncodeToString(sum[:]) + "\n"
}

// writeIni writes text as the php.ini of the version minor, and returns its
// path. A version without a php.exe gets one that is no program.
func writeIni(t *testing.T, f fixture, minor, text string) string {
	t.Helper()

	dir, err := f.home.VersionPath(minor)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, "php.exe")); err != nil {
		writeFiles(t, dir, "php.exe")
	}

	path := filepath.Join(dir, "php.ini")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestPHPIniEdited_IsOkWhenPhpvWroteEveryPhpIni(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeIni(t, f, "8.4", generatedIni("memory_limit = 1G\n"))
	writeIni(t, f, "8.5", generatedIni("memory_limit = 2G\n"))

	want := Result{ID: "php_ini_edited", Status: StatusOK, Message: Text{Key: "doctor.php_ini_edited_ok"}}
	if diff := cmp.Diff(want, result(t, f.service().Run(t.Context()), "php_ini_edited"), ignoringTheScreen()); diff != "" {
		t.Errorf("php_ini_edited over two php.ini that phpv wrote (-want +got):\n%s", diff)
	}
}

func TestPHPIniEdited_NamesEveryVersionWhosePhpIniWasEditedInOrder(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	clean := writeIni(t, f, "8.3", generatedIni("memory_limit = 1G\n"))
	// 8.5 keeps the hash line of the text it had before a hand edit, and 8.4
	// has none, like the php.ini of the PowerShell phpv.
	handEdited := "memory_limit = 9G\n" + generatedIni("memory_limit = 1G\n")
	edited := []string{writeIni(t, f, "8.4", "memory_limit = 2G\n"), writeIni(t, f, "8.5", handEdited)}

	got := result(t, f.service().Run(t.Context()), "php_ini_edited")

	want := Result{
		ID: "php_ini_edited", Status: StatusProblem,
		Message: Text{Key: "doctor.php_ini_edited", Args: []any{"8.4, 8.5"}},
		Hint:    Text{Key: "doctor.php_ini_edited_hint"},
		Items:   edited,
	}
	if diff := cmp.Diff(want, got, ignoringTheScreen()); diff != "" {
		t.Errorf("php_ini_edited with 8.4 and 8.5 edited and %s clean (-want +got):\n%s", clean, diff)
	}
}

func TestPHPIniEdited_IgnoresAVersionWithNoPhpIni(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeFiles(t, filepath.Join(f.home.VersionsDir(), "8.4"), "php.exe")

	got := result(t, f.service().Run(t.Context()), "php_ini_edited")
	if got.Status != StatusOK {
		t.Errorf("php_ini_edited of a version with no php.ini = %+v, want ok: a missing file is not edited", got)
	}
}

func TestPHPIniEdited_IsSkippedWithNoInstalledVersion(t *testing.T) {
	t.Parallel()

	want := Result{ID: "php_ini_edited", Status: StatusSkipped, Message: Text{Key: "doctor.no_versions"}}

	if diff := cmp.Diff(want, result(t, newFixture(t).service().Run(t.Context()), "php_ini_edited"), ignoringTheScreen()); diff != "" {
		t.Errorf("php_ini_edited with no version (-want +got):\n%s", diff)
	}
}

func TestPHPIniEdited_FailsWhenAPhpIniCannotBeRead(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	// A folder in the place of the file cannot be read, and is not a missing
	// file either.
	if err := os.MkdirAll(filepath.Join(f.home.VersionsDir(), "8.4", "php.ini"), 0o750); err != nil {
		t.Fatal(err)
	}

	writeFiles(t, filepath.Join(f.home.VersionsDir(), "8.4"), "php.exe")

	got := result(t, f.service().Run(t.Context()), "php_ini_edited")
	if got.Err == nil || got.Status != StatusProblem {
		t.Errorf("php_ini_edited over a php.ini that is a folder = %+v, want a problem with the error", got)
	}
}

func TestPHPIniRead_IsSkippedWithNoActiveVersion(t *testing.T) {
	t.Parallel()

	want := Result{ID: "php_ini_read", Status: StatusSkipped, Message: Text{Key: "doctor.no_active_version"}}

	if diff := cmp.Diff(want, result(t, newFixture(t).service().Run(t.Context()), "php_ini_read"), ignoringTheScreen()); diff != "" {
		t.Errorf("php_ini_read with no active version (-want +got):\n%s", diff)
	}
}

func TestEnvironValue(t *testing.T) {
	t.Parallel()

	environ := []string{"PATH=C:\\bin", "Phprc=C:\\rc", "PHP_INI_SCAN_DIR=", "EMPTY", "FORMULA=a=b"}

	tests := []struct {
		name string
		want string
	}{
		{name: "PHPRC", want: `C:\rc`},
		{name: "phprc", want: `C:\rc`},
		{name: "PHP_INI_SCAN_DIR", want: ""},
		{name: "EMPTY", want: ""},
		{name: "FORMULA", want: "a=b"},
		{name: "MISSING", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := environValue(environ, tc.name); got != tc.want {
				t.Errorf("environValue(%q) = %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}
