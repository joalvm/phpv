//go:build !windows

package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCreatePrivateFolder_MakesAFolderForItsOwnerAlone(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "Usuario ñandú", "phpv")
	if err := CreatePrivateFolder(folder); err != nil {
		t.Fatalf("CreatePrivateFolder(%q) error = %v", folder, err)
	}

	info, err := os.Stat(folder)
	if err != nil {
		t.Fatal(err)
	}

	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		t.Errorf("the mode of %s = %v, want a folder that only its owner opens", folder, perm)
	}

	open := filepath.Join(t.TempDir(), "phpv")
	if err := os.Mkdir(open, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(open, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := CreatePrivateFolder(open); err != nil {
		t.Fatalf("CreatePrivateFolder(%q) of a folder that exists error = %v", open, err)
	}

	info, err = os.Stat(open)
	if err != nil {
		t.Fatal(err)
	}

	if perm := info.Mode().Perm(); perm != 0o755 {
		t.Errorf("the mode of %s = %v, want it kept as 0755", open, perm)
	}
}
