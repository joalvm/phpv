package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// environment returns the getenv of a fake environment.
func environment(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

// writeProgram writes a file called name in dir, and returns its path.
func writeProgram(t *testing.T, dir, name string) string {
	t.Helper()

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("a program"), 0o700); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestFindPrograms_ListsEveryFolderInTheOrderOfThePath(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	first := writeProgram(t, filepath.Join(root, "first ñandú"), programName("php"))
	second := writeProgram(t, filepath.Join(root, "second"), programName("php"))
	writeProgram(t, filepath.Join(root, "third"), programName("composer"))

	path := strings.Join([]string{
		filepath.Join(root, "first ñandú"), filepath.Join(root, "third"), filepath.Join(root, "second"),
	}, string(filepath.ListSeparator))

	got := FindPrograms("php", environment(map[string]string{"PATH": path}))
	if diff := cmp.Diff([]string{first, second}, got); diff != "" {
		t.Errorf("FindPrograms(php) (-want +got):\n%s", diff)
	}
}

func TestFindPrograms_SearchesAFolderListedTwiceOnce(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	dir := filepath.Join(root, "php")
	found := writeProgram(t, dir, programName("php"))

	path := strings.Join([]string{dir, dir + string(filepath.Separator), filepath.Join(dir, "..", "php")},
		string(filepath.ListSeparator))

	got := FindPrograms("php", environment(map[string]string{"PATH": path}))
	if diff := cmp.Diff([]string{found}, got); diff != "" {
		t.Errorf("FindPrograms(php) with one folder listed three times (-want +got):\n%s", diff)
	}
}

func TestFindPrograms_SkipsWhatIsNoProgram(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	withFolder := filepath.Join(root, "with a folder")
	found := writeProgram(t, filepath.Join(root, "real"), programName("php"))

	// A folder called like the program is no file a shell runs.
	if err := os.MkdirAll(filepath.Join(withFolder, programName("php")), 0o750); err != nil {
		t.Fatal(err)
	}

	path := strings.Join([]string{
		filepath.Join(root, "does not exist"), "", withFolder, filepath.Join(root, "real"),
	}, string(filepath.ListSeparator))

	got := FindPrograms("php", environment(map[string]string{"PATH": path}))
	if diff := cmp.Diff([]string{found}, got); diff != "" {
		t.Errorf("FindPrograms(php) (-want +got):\n%s", diff)
	}
}

func TestFindPrograms_FindsNothingWithoutAPath(t *testing.T) {
	t.Parallel()

	if got := FindPrograms("php", environment(nil)); len(got) != 0 {
		t.Errorf("FindPrograms(php) without PATH = %q, want nothing", got)
	}
}
