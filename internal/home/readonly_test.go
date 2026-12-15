package home

import (
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestIsReadOnly_ReadsTheWriteBitOfAFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	writable := filepath.Join(dir, "global.toml")
	writeTestFile(t, writable, "[extensions]\n")

	readOnly := filepath.Join(dir, "8.5.toml")
	writeTestFile(t, readOnly, "[extensions]\n")
	platformtest.ReadOnly(t, readOnly)

	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "a_file_that_can_be_written", path: writable, want: false},
		{name: "a_read_only_file", path: readOnly, want: true},
		{name: "no_file", path: filepath.Join(dir, "missing.toml"), want: false},
		{name: "no_folder_either", path: filepath.Join(dir, "missing", "8.4.toml"), want: false},
		{name: "a_folder", path: dir, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := IsReadOnly(tc.path); got != tc.want {
				t.Errorf("IsReadOnly(%q) = %v, want %v", tc.path, got, tc.want)
			}
		})
	}
}

func TestReadOnlyError_NamesTheFile(t *testing.T) {
	t.Parallel()

	err := &ReadOnlyError{Path: `C:\phpv\config\global.toml`}

	if got, want := err.Error(), `C:\phpv\config\global.toml is read-only`; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}
