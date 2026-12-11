package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// writeFiles writes each file of names inside dir, and returns their paths.
func writeFiles(t *testing.T, dir string, names ...string) []string {
	t.Helper()

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	paths := make([]string, 0, len(names))

	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("a php"), 0o700); err != nil {
			t.Fatal(err)
		}

		paths = append(paths, path)
	}

	return paths
}

func TestRun_ReportsEveryOtherPHPOfThePathOutsideThePhpvFolder(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	f := newFixture(t, key.Subkey)
	other := t.TempDir()

	xampp := writeFiles(t, filepath.Join(other, "xampp", "php"), "php.exe")
	laragon := writeFiles(t, filepath.Join(other, "laragon ñandú"), "php.bat", "php.exe")
	// What phpv puts in the PATH is its own PHP, and never reported.
	writeFiles(t, f.home.CurrentPath(), "php.exe")
	writeFiles(t, filepath.Join(f.home.VersionsDir(), "8.5"), "php.exe")
	writeFiles(t, filepath.Join(other, "tools"), "composer.exe")

	f.env["PATH"] = strings.Join([]string{
		filepath.Dir(xampp[0]), f.home.CurrentPath(), filepath.Join(other, "tools"), filepath.Dir(laragon[0]),
		strings.ToUpper(filepath.Join(f.home.VersionsDir(), "8.5")), filepath.Dir(xampp[0]) + `\`,
	}, ";")

	got, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	// The extensions follow PATHEXT, .EXE before .BAT, and a folder
	// listed twice counts once.
	want := []string{xampp[0], laragon[1], laragon[0]}
	if diff := cmp.Diff(want, got.OtherPHP); diff != "" {
		t.Errorf("Run() OtherPHP (-want +got):\n%s", diff)
	}
}

func TestRun_DoesNotReportAPHPThatOnlyAnUnexpandedEntryOfThePathFinds(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	f := newFixture(t, key.Subkey)
	other := t.TempDir()

	hidden := writeFiles(t, filepath.Join(other, "xampp", "php"), "php.exe")
	laragon := writeFiles(t, filepath.Join(other, "laragon"), "php.exe")

	// A shell does not expand %PHPV_TEST_OTHER%, so it does not find the PHP
	// of xampp, even though the variable is defined.
	f.env["PHPV_TEST_OTHER"] = other
	f.env["PATH"] = `%PHPV_TEST_OTHER%\xampp\php;` + filepath.Dir(laragon[0])

	got, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if diff := cmp.Diff([]string{laragon[0]}, got.OtherPHP); diff != "" {
		t.Errorf("Run() OtherPHP with the PHP of %s behind an unexpanded entry (-want +got):\n%s", hidden[0], diff)
	}
}
