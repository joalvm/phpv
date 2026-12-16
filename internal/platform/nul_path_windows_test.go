package platform

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// nulSuffix ends a path with a NUL byte and more text. A Windows call reads
// the path only up to the NUL, so the path names a shorter one than the
// caller wrote: each function below must refuse it, not act on the file
// that comes before the NUL.
const nulSuffix = "\x00.txt"

func TestHoldFile_RefusesAPathWithANulByteAndHoldsNothing(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "php.exe")
	writeFile(t, file, "program")

	held, err := HoldFile(file + nulSuffix)
	if err == nil {
		_ = held.Close()

		t.Fatalf("HoldFile(%q + NUL) error = nil, want an error", file)
	}

	if !errors.Is(err, syscall.EINVAL) {
		t.Errorf("HoldFile(%q + NUL) error = %v, want one that matches EINVAL", file, err)
	}

	if err := os.Rename(file, file+".old"); err != nil {
		t.Errorf("Rename(%q) after HoldFile error = %v, want a file that nothing holds", file, err)
	}
}

func TestVerifySignature_RefusesAPathWithANulByteThatStartsAtASignedFile(t *testing.T) {
	t.Parallel()

	signed := microsoftSigned(t)

	err := VerifySignature(signed+nulSuffix, "Microsoft Corporation")
	if !errors.Is(err, syscall.EINVAL) {
		t.Errorf("VerifySignature(%q + NUL) error = %v, want one that matches EINVAL: the signed file before the NUL is not the file asked for", signed, err)
	}
}

func TestSetJunction_RefusesALinkWithANulByteAndLeavesTheJunctionBeforeIt(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	link := filepath.Join(root, "current")
	first, second := versionFolder(t, root, "8.4"), versionFolder(t, root, "8.5")

	if err := SetJunction(link, first); err != nil {
		t.Fatalf("SetJunction(%q, %q) error = %v", link, first, err)
	}

	if err := SetJunction(link+nulSuffix, second); !errors.Is(err, syscall.EINVAL) {
		t.Errorf("SetJunction(%q + NUL, %q) error = %v, want one that matches EINVAL", link, second, err)
	}

	if got, err := ReadJunction(link + nulSuffix); !errors.Is(err, syscall.EINVAL) {
		t.Errorf("ReadJunction(%q + NUL) = %q, %v, want an error that matches EINVAL: the junction before the NUL is not the link asked for", link, got, err)
	}

	assertJunction(t, link, first)
}

func TestCreatePrivateFolder_RefusesAPathWithANulByteAndCreatesNothing(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "phpv")

	if err := CreatePrivateFolder(folder + nulSuffix); !errors.Is(err, syscall.EINVAL) {
		t.Errorf("CreatePrivateFolder(%q + NUL) error = %v, want one that matches EINVAL", folder, err)
	}

	if _, err := os.Stat(folder); err == nil {
		t.Errorf("Stat(%q) after CreatePrivateFolder error = nil, want the folder before the NUL not created", folder)
	}
}

func TestCheckJunctionVolume_RefusesAPathWithANulByte(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	if err := CheckJunctionVolume(root + nulSuffix); !errors.Is(err, syscall.EINVAL) {
		t.Errorf("CheckJunctionVolume(%q + NUL) error = %v, want one that matches EINVAL", root, err)
	}
}
