package platform

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// placeholderTag is the tag of a reparse point that is neither a junction
// nor a symbolic link, as a cloud-sync placeholder or an application
// execution alias is. It is a tag of Microsoft, which Windows accepts with
// no data after its header and without any privilege.
const placeholderTag = 0x8000ffff

// reparseHeaderSize is the size of the header of a reparse point whose
// tag is a tag of Microsoft: the tag, the length of the data and a word
// reserved.
const reparseHeaderSize = 8

// makePlaceholder makes path an empty folder that is a reparse point of
// placeholderTag.
func makePlaceholder(t *testing.T, path string) {
	t.Helper()

	if err := os.Mkdir(path, 0o750); err != nil {
		t.Fatalf("Mkdir(%q) error = %v", path, err)
	}

	handle, err := openReparsePoint(path, windows.GENERIC_WRITE)
	if err != nil {
		t.Fatalf("open %s to make it a reparse point: %v", path, err)
	}

	data := make([]byte, reparseHeaderSize)
	binary.LittleEndian.PutUint32(data, placeholderTag)

	if err := setReparseData(handle, data); err != nil {
		t.Fatalf("make %s a reparse point of tag %#x: %v", path, placeholderTag, err)
	}

	if err := windows.CloseHandle(handle); err != nil {
		t.Fatalf("close %s: %v", path, err)
	}
}

func TestSetJunction_RefusesAReparsePointThatIsNoJunctionAndTouchesNothing(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	link := filepath.Join(root, "current")
	target := versionFolder(t, root, "8.5")

	makePlaceholder(t, link)

	_, err := ReadJunction(link)
	assertNotJunction(t, link, err)

	assertNotJunction(t, link, SetJunction(link, target))

	// A junction written over the placeholder would read as one now.
	_, err = ReadJunction(link)
	assertNotJunction(t, link, err)
}

func TestReadJunction_RefusesADeviceThatIsNoFolder(t *testing.T) {
	t.Parallel()

	// The NUL device opens like a folder does, and answers no control code
	// for a reparse point: that is no *NotJunctionError, and no folder.
	got, err := ReadJunction(`\\.\NUL`)
	if !errors.Is(err, windows.ERROR_INVALID_FUNCTION) {
		t.Errorf(`ReadJunction(\\.\NUL) = %q, %v, want an error that matches ERROR_INVALID_FUNCTION`, got, err)
	}

	if _, ok := errors.AsType[*NotJunctionError](err); ok {
		t.Errorf(`ReadJunction(\\.\NUL) error = %v, want no *NotJunctionError: a device is not a folder that holds something else`, err)
	}
}

func TestSetJunction_ALinkInAFolderThatIsMissingIsNotCreated(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	missing := filepath.Join(root, "missing")
	target := versionFolder(t, root, "8.5")

	if err := SetJunction(filepath.Join(missing, "current"), target); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("SetJunction(a link in a missing folder, %q) error = %v, want one that matches fs.ErrNotExist", target, err)
	}

	if _, err := os.Lstat(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Lstat(%q) after the failed SetJunction error = %v, want the missing folder still missing", missing, err)
	}
}
