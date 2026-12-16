package setup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOtherPHP_IsAnEmptyListWhenThePathFindsNone(t *testing.T) {
	t.Parallel()

	f := newFixture(t, "")
	f.env["PATH"] = filepath.Join(t.TempDir(), "missing") + string(filepath.ListSeparator) + t.TempDir()

	got := f.service().otherPHP()
	if got == nil || len(got) != 0 {
		t.Errorf("otherPHP() = %q, want an empty list that stays a list", got)
	}
}

func TestIsBelow_AFolderThatDoesNotExistHoldsNothing(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "missing")
	if path := filepath.Join(root, "php.exe"); isBelow(root, path) {
		t.Errorf("isBelow(%q, %q) = true, want false: the folder is not on disk", root, path)
	}
}

func TestIsBelow_ComparesPathsInsideAFolderOnly(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "phpv")
	if err := os.Mkdir(root, 0o750); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "file_inside", path: filepath.Join(root, "versions", "8.5", "php.exe"), want: true},
		{name: "file_of_the_folder", path: filepath.Join(root, "php.exe"), want: true},
		{name: "the_folder_itself", path: root, want: false},
		{name: "sibling_that_starts_with_its_name", path: root + "-old" + string(filepath.Separator) + "php.exe", want: false},
		{name: "file_of_the_parent", path: filepath.Join(filepath.Dir(root), "php.exe"), want: false},
		{name: "path_that_cannot_be_compared", path: "relative" + string(filepath.Separator) + "php.exe", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := isBelow(root, tc.path); got != tc.want {
				t.Errorf("isBelow(%q, %q) = %v, want %v", root, tc.path, got, tc.want)
			}
		})
	}
}
