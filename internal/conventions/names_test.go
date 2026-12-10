package conventions

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// isCategoryName reports whether name promises a category instead of a
// subject. go-code-style bans these names for files and go-architecture
// for packages, so both rules read this one list.
func isCategoryName(name string) bool {
	switch name {
	case "util", "utils", "helper", "helpers", "common", "shared", "misc",
		"types", "constants", "models", "interfaces":
		return true
	}

	return false
}

// categoryFileNames returns the Go files under root named after a
// category, judged by their subject: helpers_windows.go is helpers.
func categoryFileNames(root string) ([]string, error) {
	found, err := walkTree(root)
	if err != nil {
		return nil, err
	}

	var named []string

	for _, rel := range found.goFiles {
		if isCategoryName(fileSubject(path.Base(rel))) {
			named = append(named, rel)
		}
	}

	return named, nil
}

// fileSubject strips from a file name what Go gives a meaning: the
// extension, the _test suffix and the _windows or _other suffix.
func fileSubject(name string) string {
	subject := strings.TrimSuffix(name, ".go")
	subject = strings.TrimSuffix(subject, "_test")
	subject = strings.TrimSuffix(subject, "_windows")

	return strings.TrimSuffix(subject, "_other")
}

// categoryPackageDirs returns the folders under cmd/ and internal/, at any
// depth, whose exact name is a category: internal/commonmark passes.
func categoryPackageDirs(root string) ([]string, error) {
	found, err := walkTree(root)
	if err != nil {
		return nil, err
	}

	var named []string

	for _, rel := range found.dirs {
		if !strings.HasPrefix(rel, "cmd/") && !strings.HasPrefix(rel, "internal/") {
			continue
		}

		if isCategoryName(path.Base(rel)) {
			named = append(named, rel)
		}
	}

	return named, nil
}

func TestCategoryFileNames_ReportsFilesNamedAfterACategory(t *testing.T) {
	t.Parallel()

	root := filepath.Join("testdata", "names")

	got, err := categoryFileNames(root)
	if err != nil {
		t.Fatalf("categoryFileNames(%q) error = %v", root, err)
	}

	// errors.go passes: it holds a package's error contract.
	want := []string{"helpers_windows.go", "types_test.go", "utils.go"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("categoryFileNames(%q) (-want +got):\n%s", root, diff)
	}
}

func TestCategoryPackageDirs_ReportsOnlyExactNamesUnderCmdAndInternal(t *testing.T) {
	t.Parallel()

	root := filepath.Join("testdata", "names")

	got, err := categoryPackageDirs(root)
	if err != nil {
		t.Fatalf("categoryPackageDirs(%q) error = %v", root, err)
	}

	// internal/commonmark passes, and so does examples/common, which is
	// outside cmd/ and internal/.
	want := []string{"internal/common", "internal/phpini/models"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("categoryPackageDirs(%q) (-want +got):\n%s", root, diff)
	}
}

func TestFileSubject_StripsTheSuffixesGoGivesAMeaning(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		file string
		want string
	}{
		{name: "plain", file: "layer_file.go", want: "layer_file"},
		{name: "test", file: "types_test.go", want: "types"},
		{name: "windows", file: "junction_windows.go", want: "junction"},
		{name: "other", file: "junction_other.go", want: "junction"},
		{name: "windows_test", file: "helpers_windows_test.go", want: "helpers"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := fileSubject(tc.file); got != tc.want {
				t.Errorf("fileSubject(%q) = %q, want %q", tc.file, got, tc.want)
			}
		})
	}
}

func TestCategoryNames_RepositorySkipsItsFixtures(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "..")
	fixtureFile := "internal/conventions/testdata/names/utils.go"
	fixtureDir := "internal/conventions/testdata/names/internal/common"

	for _, fixture := range []string{fixtureFile, fixtureDir} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(fixture))); err != nil {
			t.Fatalf("the fixture %s is missing, so the test proves nothing: %v", fixture, err)
		}
	}

	files, err := categoryFileNames(root)
	if err != nil {
		t.Fatalf("categoryFileNames(%q) error = %v", root, err)
	}

	if slices.Contains(files, fixtureFile) {
		t.Errorf("categoryFileNames(%q) = %q, want the fixture %s skipped", root, files, fixtureFile)
	}

	dirs, err := categoryPackageDirs(root)
	if err != nil {
		t.Fatalf("categoryPackageDirs(%q) error = %v", root, err)
	}

	if slices.Contains(dirs, fixtureDir) {
		t.Errorf("categoryPackageDirs(%q) = %q, want the fixture %s skipped", root, dirs, fixtureDir)
	}
}

func TestCategoryNames_RepositoryPasses(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "..")

	files, err := categoryFileNames(root)
	if err != nil {
		t.Fatalf("categoryFileNames(%q) error = %v", root, err)
	}

	if len(files) != 0 {
		t.Errorf("categoryFileNames(%q) = %q, want none", root, files)
	}

	dirs, err := categoryPackageDirs(root)
	if err != nil {
		t.Fatalf("categoryPackageDirs(%q) error = %v", root, err)
	}

	if len(dirs) != 0 {
		t.Errorf("categoryPackageDirs(%q) = %q, want none", root, dirs)
	}
}
