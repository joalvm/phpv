package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// absentDrive returns the root of a drive letter that no volume of this
// machine uses, like Q:\.
func absentDrive(t *testing.T) string {
	t.Helper()

	for letter := 'Z'; letter >= 'D'; letter-- {
		root := string(letter) + `:\`
		if _, err := os.Stat(root); errors.Is(err, fs.ErrNotExist) {
			return root
		}
	}

	t.Skip("every drive letter from D to Z names a volume")

	return ""
}

func TestCheckJunctionVolume_RefusesAFolderOnADriveThatDoesNotExist(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(absentDrive(t), "phpv", "versions")

	err := CheckJunctionVolume(dir)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("CheckJunctionVolume(%q) error = %v, want one that matches fs.ErrNotExist", dir, err)
	}

	if _, ok := errors.AsType[*JunctionUnsupportedError](err); ok {
		t.Errorf("CheckJunctionVolume(%q) error = %v, want no *JunctionUnsupportedError: a missing drive is no drive that lacks junctions", dir, err)
	}
}

func TestCheckJunctionVolume_RefusesTheNamespaceOfNamedPipes(t *testing.T) {
	t.Parallel()

	// The named pipes are a volume of their own, whose file system keeps no
	// reparse points, as a FAT drive keeps none.
	const pipes = `\\.\pipe\`

	err := CheckJunctionVolume(pipes)

	unsupported, ok := errors.AsType[*JunctionUnsupportedError](err)
	if !ok || unsupported.Folder != pipes {
		t.Errorf("CheckJunctionVolume(%q) error = %v, want a *JunctionUnsupportedError for it", pipes, err)
	}
}

func TestCheckJunctionVolume_RefusesADeviceThatHasNoVolume(t *testing.T) {
	t.Parallel()

	const device = `\\.\NUL`

	err := CheckJunctionVolume(device)
	if err == nil {
		t.Fatalf("CheckJunctionVolume(%q) error = nil, want an error", device)
	}

	if _, ok := errors.AsType[*JunctionUnsupportedError](err); ok {
		t.Errorf("CheckJunctionVolume(%q) error = %v, want no *JunctionUnsupportedError: Windows could not read the volume, which says nothing about junctions", device, err)
	}
}

func TestCreatePrivateFolder_RefusesAFolderBelowAFileAndLeavesTheFile(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "phpv")
	writeFile(t, file, "not a folder")

	for name, path := range map[string]string{
		"a_folder_in_the_file": filepath.Join(file, "versions"),
		"a_deeper_folder":      filepath.Join(file, "versions", "8.5"),
		"a_name_with_a_stream": filepath.Join(filepath.Dir(file), "a:b"),
		"a_name_with_a_mark":   filepath.Join(filepath.Dir(file), "a?b"),
	} {
		t.Run(name, func(t *testing.T) {
			if err := CreatePrivateFolder(path); err == nil {
				t.Errorf("CreatePrivateFolder(%q) error = nil, want an error", path)
			}
		})
	}

	assertContent(t, file, "not a folder")

	entries, err := os.ReadDir(filepath.Dir(file))
	if err != nil || len(entries) != 1 {
		t.Errorf("ReadDir(%q) = %v, %v, want only the file: a refused folder leaves nothing behind", filepath.Dir(file), entries, err)
	}
}
