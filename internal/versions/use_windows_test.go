package versions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// pathOf returns an environment whose PATH is path, and whose shell runs the
// programs that Windows runs.
func pathOf(path string) func(string) string {
	return func(name string) string {
		return map[string]string{"PATH": path, "PATHEXT": ".COM;.EXE;.BAT;.CMD"}[name]
	}
}

// phpFolder returns a folder with a php.exe, like another PHP in the PATH.
func phpFolder(t *testing.T) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "other php")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(dir, "php.exe"), "7.4.33")

	return dir
}

func TestCheckPath_TellsWhetherTheFirstPHPIsTheActiveOne(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})
	activate(t, h, "8.5")
	other := phpFolder(t)
	empty := t.TempDir()

	batch := filepath.Join(t.TempDir(), "batch")
	if err := os.Mkdir(batch, 0o750); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(batch, "php.bat"), "@echo off")

	folderNamedPHP := t.TempDir()
	if err := os.Mkdir(filepath.Join(folderNamedPHP, "php.exe"), 0o750); err != nil {
		t.Fatal(err)
	}

	current, pinned := h.CurrentPath(), filepath.Join(h.VersionsDir(), "8.5")
	sep := string(os.PathListSeparator)

	cases := []struct {
		name     string
		path     string
		warning  pathWarning
		otherPHP string
	}{
		{name: "empty_path", path: "", warning: phpNotInPath},
		{name: "no_php", path: empty + sep + folderNamedPHP, warning: phpNotInPath},
		{name: "current_only", path: current, warning: pathOK},
		{name: "current_with_a_final_separator", path: current + string(filepath.Separator), warning: pathOK},
		{name: "current_after_folders_without_php", path: sep + empty + sep + sep + folderNamedPHP + sep + current, warning: pathOK},
		{name: "current_before_another", path: current + sep + other, warning: pathOK},
		{name: "another_before_current", path: other + sep + current, warning: otherPHPFirst, otherPHP: other},
		{name: "a_batch_file_before_current", path: batch + sep + current, warning: otherPHPFirst, otherPHP: batch},
		{name: "current_in_capitals", path: strings.ToUpper(current), warning: pathOK},
		{name: "current_in_quotes", path: `"` + current + `"`, warning: pathOK},
		{name: "the_folder_of_the_active_version", path: pinned + sep + current, warning: otherPHPFirst, otherPHP: pinned},
		{name: "another_only", path: empty + sep + other, warning: otherPHPFirst, otherPHP: other},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			warning, otherPHP := New(h, Options{Getenv: pathOf(tc.path)}).checkPath()
			if warning != tc.warning || otherPHP != tc.otherPHP {
				t.Errorf("checkPath() with PATH %q = %q, %q, want %q, %q", tc.path, warning, otherPHP, tc.warning, tc.otherPHP)
			}
		})
	}
}

func TestCheckPath_KnowsCurrentBelowAShortName(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})
	activate(t, h, "8.5")

	path := filepath.Join(platformtest.ShortPath(t, h.Root()), "current")

	warning, otherPHP := New(h, Options{Getenv: pathOf(path)}).checkPath()
	if warning != pathOK || otherPHP != "" {
		t.Errorf("checkPath() with PATH %q = %q, %q, want no warning", path, warning, otherPHP)
	}
}
