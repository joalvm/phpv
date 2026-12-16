package home

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestWriteFile_WritesTheWholeFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// old is the content already at the path, or "" for no file.
		old  string
		data string
	}{
		{name: "replaces_an_existing_file", old: "memory_limit = 128M\n", data: "memory_limit = -1\n"},
		{name: "creates_a_missing_file", data: "[extensions]\ncurl = true\n"},
		{name: "replaces_with_nothing", old: "memory_limit = 128M\n", data: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := filepath.Join(t.TempDir(), "versions", "8.5 ñandú")
			if err := os.MkdirAll(dir, 0o750); err != nil {
				t.Fatalf("create %s: %v", dir, err)
			}

			path := filepath.Join(dir, "php.ini")
			if tc.old != "" {
				writeTestFile(t, path, tc.old)
			}

			if err := New(t.TempDir(), Options{}).WriteFile(path, []byte(tc.data)); err != nil {
				t.Fatalf("WriteFile(%q, %q) error = %v", path, tc.data, err)
			}

			assertContent(t, path, tc.data)
			assertEntries(t, dir, "php.ini")
		})
	}
}

func TestWriteFile_FailsWithoutTouchingAMissingFolder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	dir := filepath.Join(root, "config")
	path := filepath.Join(dir, "8.5.toml")

	err := New(t.TempDir(), Options{}).WriteFile(path, []byte("[extensions]\n"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("WriteFile(%q) in a missing folder error = %v, want one that matches fs.ErrNotExist", path, err)
	}

	assertNamesPath(t, err, path)

	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(%q) after WriteFile error = %v, want the folder still missing", dir, err)
	}

	assertEntries(t, root)
}

func TestWriteFile_KeepsTheTargetWhenTheRenameFails(t *testing.T) {
	t.Parallel()

	// No system renames a file over a folder, so the rename is the step
	// that fails, after the temporary file is written.
	dir := t.TempDir()
	path := filepath.Join(dir, "php.ini")
	if err := os.Mkdir(path, 0o750); err != nil {
		t.Fatalf("create %s: %v", path, err)
	}

	kept := filepath.Join(path, "kept.txt")
	writeTestFile(t, kept, "keep")

	err := New(t.TempDir(), Options{BusyWait: testBusyWait}).WriteFile(path, []byte("memory_limit = -1\n"))
	if err == nil {
		t.Fatalf("WriteFile(%q) over a folder error = nil, want an error", path)
	}

	assertNamesPath(t, err, path)
	assertContent(t, kept, "keep")
	assertEntries(t, dir, "php.ini")
}

// assertNamesPath fails unless the message of err names path, so a user
// who reads it with --verbose knows which file kept its content.
func assertNamesPath(t *testing.T, err error, path string) {
	t.Helper()

	if !strings.Contains(err.Error(), path) {
		t.Errorf("error = %q, want it to name %s", err, path)
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func assertContent(t *testing.T, path, want string) {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}

	if string(content) != want {
		t.Errorf("ReadFile(%q) = %q, want %q", path, content, want)
	}
}

// assertEntries fails unless the names in dir are exactly want, so a test
// sees any temporary file left behind.
func assertEntries(t *testing.T, dir string, want ...string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir(%q) error = %v", dir, err)
	}

	got := []string{}
	for _, entry := range entries {
		got = append(got, entry.Name())
	}

	want = append([]string{}, want...)
	slices.Sort(want)

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("entries of %s (-want +got):\n%s", dir, diff)
	}
}
