package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// under returns the path of file under folder, with the separator of the
// system.
func under(folder string, parts ...string) string {
	return filepath.Join(append([]string{folder}, parts...)...)
}

func TestCandidates_AreTheFilesPHPAsksWindowsForInTheOrderWindowsLooks(t *testing.T) {
	t.Parallel()

	php, cwd, absolute := t.TempDir(), t.TempDir(), t.TempDir()
	proc := process{dir: php, cwd: cwd}
	sep := string(os.PathSeparator)

	tests := []struct {
		name string
		proc process
		dir  string
		file string
		want []string
	}{
		{
			// Windows adds .dll to a name that has no dot, and the first name
			// is tried in each folder before the second one is tried in any.
			name: "a_name_with_no_dot", proc: proc, dir: "ext", file: "curl",
			want: []string{
				under(php, "ext", "curl.dll"), under(cwd, "ext", "curl.dll"),
				under(php, "ext", "php_curl.dll"), under(cwd, "ext", "php_curl.dll"),
			},
		},
		{
			name: "a_name_with_dll", proc: proc, dir: "ext", file: "php_curl.dll",
			want: []string{
				under(php, "ext", "php_curl.dll"), under(cwd, "ext", "php_curl.dll"),
				under(php, "ext", "php_php_curl.dll.dll"), under(cwd, "ext", "php_php_curl.dll.dll"),
			},
		},
		{
			// A name with any dot keeps its extension: Windows adds no .dll.
			name: "a_name_with_another_extension", proc: proc, dir: "ext", file: "curl.bar",
			want: []string{
				under(php, "ext", "curl.bar"), under(cwd, "ext", "curl.bar"),
				under(php, "ext", "php_curl.bar.dll"), under(cwd, "ext", "php_curl.bar.dll"),
			},
		},
		{
			name: "a_folder_that_ends_with_a_separator", proc: proc, dir: "ext" + sep, file: "curl",
			want: []string{
				under(php, "ext", "curl.dll"), under(cwd, "ext", "curl.dll"),
				under(php, "ext", "php_curl.dll"), under(cwd, "ext", "php_curl.dll"),
			},
		},
		{
			name: "an_absolute_folder_is_the_only_one", proc: proc, dir: absolute, file: "curl",
			want: []string{under(absolute, "curl.dll"), under(absolute, "php_curl.dll")},
		},
		{
			name: "no_current_folder", proc: process{dir: php}, dir: "ext", file: "curl",
			want: []string{under(php, "ext", "curl.dll"), under(php, "ext", "php_curl.dll")},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tc.want, candidates(tc.proc, tc.dir, tc.file)); diff != "" {
				t.Errorf("candidates(%q, %q) (-want +got):\n%s", tc.dir, tc.file, diff)
			}
		})
	}
}

// modulesAt runs the fake as php.exe with php as its folder, started in
// cwd, with the php.ini at ini and -m, and returns its stdout and stderr.
func modulesAt(t *testing.T, php, cwd, ini string) (string, string) {
	t.Helper()

	var stdout, stderr strings.Builder

	args := append(append([]string{"-c", ini}, checkFlags()...), "-m")
	if code := run(args, process{dir: php, cwd: cwd}, &stdout, &stderr); code != 0 {
		t.Fatalf("php %q in %s exit %d, stderr %q; want exit 0", args, cwd, code, stderr.String())
	}

	return stdout.String(), stderr.String()
}

func TestRun_ADLLInTheCurrentFolderLoadsWhenWindowsFindsItByTheNamePHPAsksFor(t *testing.T) {
	t.Parallel()

	// A relative extension_dir is looked up in the folder of php.exe, which
	// has no ext folder here, and then in the current folder.
	tests := []struct {
		name      string
		file      string
		extension string
		loaded    bool
	}{
		{name: "a_short_name_finds_the_file_with_dll", file: "curl.dll", extension: "curl", loaded: true},
		{name: "a_short_name_finds_the_file_with_the_prefix", file: "php_curl.dll", extension: "curl", loaded: true},
		{name: "a_name_with_dll_finds_that_file", file: "curl.dll", extension: "curl.dll", loaded: true},
		{name: "a_name_with_the_prefix_finds_that_file", file: "php_curl.dll", extension: "php_curl.dll", loaded: true},
		{name: "a_full_name_does_not_find_a_file_without_the_prefix", file: "curl.dll", extension: "php_curl.dll"},
		{name: "a_name_with_dll_does_not_find_a_file_with_the_prefix", file: "php_curl.dll", extension: "curl.dll"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			php, project := t.TempDir(), t.TempDir()
			writeDLLs(t, filepath.Join(project, "ext"), tc.file)

			ini := writeIni(t, `extension_dir = "ext"`, "extension="+tc.extension)
			stdout, stderr := modulesAt(t, php, project, ini)

			wantErr := "Warning: " + unableToLoad("ext", tc.extension) + " in Unknown on line 0\n"
			if tc.loaded {
				wantErr = ""
			}

			if listed := strings.Contains(stdout, "\ncurl\n"); listed != tc.loaded || stderr != wantErr {
				t.Errorf("php -m with extension=%s and ext\\%s in the current folder lists curl = %t, stderr %q; want %t, stderr %q",
					tc.extension, tc.file, listed, stderr, tc.loaded, wantErr)
			}
		})
	}
}

func TestRun_TheFolderOfPHPComesBeforeTheCurrentFolderAndAnAbsoluteFolderHasNoOther(t *testing.T) {
	t.Parallel()

	php, project := t.TempDir(), t.TempDir()
	writeDLLs(t, filepath.Join(php, "ext"), "php_curl.dll")
	writeDLLs(t, filepath.Join(project, "ext"), "php_gd.dll")

	tests := []struct {
		name    string
		ini     []string
		listed  string
		missing string
	}{
		{name: "a_dll_beside_php", ini: []string{`extension_dir = "ext"`, "extension=php_curl.dll"}, listed: "curl"},
		{name: "a_dll_in_the_current_folder", ini: []string{`extension_dir = "ext"`, "extension=php_gd.dll"}, listed: "gd"},
		{name: "an_absolute_folder_without_the_dll", ini: []string{"extension_dir = " + filepath.Join(php, "ext"), "extension=php_gd.dll"}, missing: "php_gd.dll"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			stdout, stderr := modulesAt(t, php, project, writeIni(t, tc.ini...))

			if tc.missing != "" {
				if want := "Warning: " + unableToLoad(strings.TrimPrefix(tc.ini[0], "extension_dir = "), tc.missing) + " in Unknown on line 0\n"; stderr != want || strings.Contains(stdout, "\ngd\n") {
					t.Errorf("php -c %q -m in %s = %q, stderr %q; want gd missing and stderr %q: an absolute folder is the only one PHP reads", tc.ini, project, stdout, stderr, want)
				}

				return
			}

			if !strings.Contains(stdout, "\n"+tc.listed+"\n") || stderr != "" {
				t.Errorf("php -c %q -m in %s = %q, stderr %q; want %s listed and no error", tc.ini, project, stdout, stderr, tc.listed)
			}
		})
	}
}
