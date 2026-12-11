//go:build !windows

package platform

import (
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// programName is the file name of program on the systems other than
// Windows: the name alone.
func programName(program string) string {
	return program
}

func TestFindPrograms_FindsTheNameAlone(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "php")
	found := writeProgram(t, dir, "php")
	writeProgram(t, dir, "php.exe")
	writeProgram(t, dir, "PHP")

	got := FindPrograms("php", environment(map[string]string{"PATH": dir, "PATHEXT": ".EXE"}))
	if diff := cmp.Diff([]string{found}, got); diff != "" {
		t.Errorf("FindPrograms(php) (-want +got):\n%s", diff)
	}
}

func TestFindPrograms_ComparesFoldersWithCaseOutsideWindows(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	lower := writeProgram(t, filepath.Join(root, "php"), "php")
	upper := writeProgram(t, filepath.Join(root, "PHP"), "php")

	path := filepath.Join(root, "php") + string(filepath.ListSeparator) + filepath.Join(root, "PHP")

	got := FindPrograms("php", environment(map[string]string{"PATH": path}))
	if diff := cmp.Diff([]string{lower, upper}, got); diff != "" {
		t.Errorf("FindPrograms(php) over two folders that differ by case (-want +got):\n%s", diff)
	}
}

func TestExpandFolder_ReturnsTheFolderAsItIs(t *testing.T) {
	t.Parallel()

	got := ExpandFolder("%PHPV_TEST_HOME%/composer", environment(map[string]string{"PHPV_TEST_HOME": "/phpv"}))
	if want := "%PHPV_TEST_HOME%/composer"; got != want {
		t.Errorf("ExpandFolder() = %q, want %q", got, want)
	}
}
