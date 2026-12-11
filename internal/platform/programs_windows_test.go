package platform

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// programName is the file name of program on Windows: a .exe.
func programName(program string) string {
	return program + ".exe"
}

func TestFindPrograms_TriesTheExtensionsInTheOrderOfPATHEXT(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "php")
	bat := writeProgram(t, dir, "php.bat")
	exe := writeProgram(t, dir, "php.exe")
	writeProgram(t, dir, "php.txt")

	tests := []struct {
		name    string
		pathext string
		want    []string
	}{
		{name: "unset", pathext: "", want: []string{exe, bat}},
		{name: "bat_first", pathext: ".BAT;.EXE", want: []string{bat, exe}},
		{name: "exe_only", pathext: ".EXE", want: []string{exe}},
		{name: "lowercase", pathext: ".exe;.bat", want: []string{exe, bat}},
		{name: "entries_that_are_no_extension", pathext: ";php;.BAT;;.EXE", want: []string{bat, exe}},
		{name: "none_matches", pathext: ".CMD;.COM", want: nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := FindPrograms("php", environment(map[string]string{"PATH": dir, "PATHEXT": tc.pathext}))
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("FindPrograms(php) with PATHEXT %q (-want +got):\n%s", tc.pathext, diff)
			}
		})
	}
}

func TestFindPrograms_NamesTheFileAsTheFolderSpellsIt(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "php")
	found := writeProgram(t, dir, "PHP.Exe")

	got := FindPrograms("php", environment(map[string]string{"PATH": dir, "PATHEXT": ".COM;.EXE"}))
	if diff := cmp.Diff([]string{found}, got); diff != "" {
		t.Errorf("FindPrograms(php) over PHP.Exe (-want +got):\n%s", diff)
	}
}

func TestFindPrograms_ComparesFoldersAsTheUserPathDoes(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	dir := filepath.Join(root, "Php Ñandú")
	found := writeProgram(t, dir, "php.exe")

	// The same folder as its variable, as the other case and as itself,
	// with a trailing \.
	path := strings.Join([]string{
		`%PHPV_TEST_ROOT%\Php Ñandú`, strings.ToUpper(dir), dir + `\`, dir,
	}, ";")

	got := FindPrograms("php", environment(map[string]string{"PATH": path, "PHPV_TEST_ROOT": root}))
	if diff := cmp.Diff([]string{found}, got); diff != "" {
		t.Errorf("FindPrograms(php) with one folder spelled four ways (-want +got):\n%s", diff)
	}
}

func TestFindPrograms_KeepsAFolderWhoseVariableIsUndefined(t *testing.T) {
	t.Parallel()

	got := FindPrograms("php", environment(map[string]string{"PATH": `%PHPV_TEST_UNDEFINED%\php`}))
	if len(got) != 0 {
		t.Errorf("FindPrograms(php) over an undefined variable = %q, want nothing", got)
	}
}

func TestFindPrograms_ReadsQuotedFolders(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "php; with a semicolon")
	found := writeProgram(t, dir, "php.exe")

	got := FindPrograms("php", environment(map[string]string{"PATH": `"` + dir + `"`}))
	if diff := cmp.Diff([]string{found}, got); diff != "" {
		t.Errorf("FindPrograms(php) over a quoted folder (-want +got):\n%s", diff)
	}
}

func TestExpandFolder_ExpandsTheVariablesItKnowsAndKeepsTheRest(t *testing.T) {
	t.Parallel()

	got := ExpandFolder(`%PHPV_TEST_HOME%\composer;%PHPV_TEST_UNDEFINED%`, environment(map[string]string{"PHPV_TEST_HOME": `C:\phpv`}))
	if want := `C:\phpv\composer;%PHPV_TEST_UNDEFINED%`; got != want {
		t.Errorf("ExpandFolder() = %q, want %q", got, want)
	}
}
