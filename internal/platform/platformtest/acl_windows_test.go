package platformtest

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestOpenFolder_PassesEveryoneDownToWhatItHolds(t *testing.T) {
	t.Parallel()

	open := filepath.Join(t.TempDir(), "abierta ñandú")
	OpenFolder(t, open)

	inside := filepath.Join(open, "dentro")
	OpenFolder(t, inside)

	got := ReadAccess(t, inside)
	if _, ok := got.Allowed[Everyone]; !ok {
		t.Errorf("ReadAccess(%q) = %s, want Everyone let in", inside, got.SDDL)
	}

	if _, ok := got.Allowed[UserSID(t)]; !ok {
		t.Errorf("ReadAccess(%q) = %s, want the user let in", inside, got.SDDL)
	}
}

func TestDenyNewFiles_RefusesANewFileAndLeavesWhatTheFolderHolds(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	held := filepath.Join(dir, "held.txt")
	inside := filepath.Join(dir, "inside")

	if err := os.Mkdir(inside, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(held, []byte("held"), 0o600); err != nil {
		t.Fatal(err)
	}

	DenyNewFiles(t, dir)

	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("new"), 0o600); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("create a file in a folder that refuses new files = %v, want an error of fs.ErrPermission", err)
	}

	if err := os.WriteFile(filepath.Join(inside, "new.txt"), []byte("new"), 0o600); err != nil {
		t.Errorf("create a file in a folder inside a folder that refuses new files = %v, want nil", err)
	}

	if got, err := os.ReadFile(held); err != nil || string(got) != "held" {
		t.Errorf("read %s = %q, %v, want %q", held, got, err, "held")
	}

	if err := os.WriteFile(held, []byte("changed"), 0o600); err != nil {
		t.Errorf("change %s in a folder that refuses new files = %v, want nil", held, err)
	}

	if err := os.Remove(held); err != nil {
		t.Errorf("remove %s from a folder that refuses new files = %v, want nil", held, err)
	}
}

func TestShareFolder_LetsAnAccountChangeWhatTheFolderHoldsAndTakesNothingFromTheParent(t *testing.T) {
	t.Parallel()

	const stranger = "S-1-9-4242-9"

	folder := t.TempDir()
	ShareFolder(t, folder, stranger)

	got := ReadAccess(t, folder)
	if !got.Protected {
		t.Errorf("ReadAccess(%q) = %s, want a list that takes nothing from the parent", folder, got.SDDL)
	}

	if mask := got.Allowed[stranger]; mask&windows.DELETE == 0 || mask&windows.FILE_WRITE_DATA == 0 {
		t.Errorf("ReadAccess(%q) = %s, want %s to hold the right to write and to delete", folder, got.SDDL, stranger)
	}

	if _, ok := got.Allowed[UserSID(t)]; !ok || len(got.Allowed) != 2 {
		t.Errorf("ReadAccess(%q) = %s, want the user and %s let in, and no one else", folder, got.SDDL, stranger)
	}

	inside := filepath.Join(folder, "inside")
	if err := os.Mkdir(inside, 0o700); err != nil {
		t.Fatal(err)
	}

	if _, ok := ReadAccess(t, inside).Allowed[stranger]; !ok {
		t.Errorf("ReadAccess(%q) = %s, want the entry of %s passed down", inside, ReadAccess(t, inside).SDDL, stranger)
	}
}
