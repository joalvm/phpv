package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSameFile_ComparesWhatIsOnDiskAndNotTheSpelling(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	first := filepath.Join(dir, "first.ini")
	other := filepath.Join(dir, "other.ini")
	linked := filepath.Join(dir, "linked.ini")
	missing := filepath.Join(dir, "missing.ini")

	for _, path := range []string{first, other} {
		if err := os.WriteFile(path, []byte("one"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.Link(first, linked); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		a, b string
		want bool
	}{
		{name: "one_file_by_two_names", a: first, b: linked, want: true},
		{name: "one_folder_by_two_spellings", a: dir, b: dir + string(filepath.Separator) + ".", want: true},
		{name: "two_files_with_the_same_text", a: first, b: other, want: false},
		{name: "a_folder_and_a_file_of_it", a: dir, b: first, want: false},
		{name: "a_missing_file", a: first, b: missing, want: false},
		{name: "two_missing_files", a: missing, b: missing, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := SameFile(tc.a, tc.b); got != tc.want {
				t.Errorf("SameFile(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
}
