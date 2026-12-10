package platform

import (
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/windows"
)

// The tests below read a PE file that Microsoft's linker wrote, so the
// readers do not only agree with platformtest.WritePE.

func TestReadExports_Kernel32ExportsCreateFileW(t *testing.T) {
	t.Parallel()

	path := systemFile(t, "kernel32.dll")

	names, err := ReadExports(path)
	if err != nil {
		t.Fatalf("ReadExports(%q) error = %v", path, err)
	}

	if !slices.Contains(names, "CreateFileW") || !slices.IsSorted(names) {
		t.Errorf("ReadExports(%q) = %d names, want them sorted, CreateFileW among them", path, len(names))
	}
}

func TestReadLinkerVersion_Kernel32HasOne(t *testing.T) {
	t.Parallel()

	path := systemFile(t, "kernel32.dll")

	// Microsoft's linker never writes 0.0, the zero value of a failed read.
	if version, err := ReadLinkerVersion(path); err != nil || version.Major == 0 {
		t.Errorf("ReadLinkerVersion(%q) = %v, %v, want a version and no error", path, version, err)
	}
}

// systemFile returns the path of name in the Windows system folder.
func systemFile(t *testing.T, name string) string {
	t.Helper()

	dir, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatalf("GetSystemDirectory error = %v", err)
	}

	return filepath.Join(dir, name)
}
