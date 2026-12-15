package platform

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestSetJunction_RewritesTheJunctionInPlace(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	link := filepath.Join(root, "current")
	first, second := versionFolder(t, root, "8.4"), versionFolder(t, root, "8.5")

	if err := SetJunction(link, first); err != nil {
		t.Fatalf("SetJunction(%q, %q) error = %v", link, first, err)
	}

	before, err := os.Lstat(link)
	if err != nil {
		t.Fatalf("Lstat(%q) error = %v", link, err)
	}

	if err := SetJunction(link, second); err != nil {
		t.Fatalf("SetJunction(%q, %q) error = %v", link, second, err)
	}

	after, err := os.Lstat(link)
	if err != nil {
		t.Fatalf("Lstat(%q) error = %v", link, err)
	}

	if !os.SameFile(before, after) {
		t.Errorf("SetJunction(%q, %q) put another file at the link, want its target rewritten in place", link, second)
	}

	// os.Readlink decodes the reparse data on its own, as Windows does.
	if got, err := os.Readlink(link); err != nil || got != second {
		t.Errorf("os.Readlink(%q) = %q, %v, want %q", link, got, err, second)
	}
}

func TestSetJunction_RefusesASymbolicLink(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	link := filepath.Join(root, "current")
	pointed := versionFolder(t, root, "8.4")

	if err := os.Symlink(pointed, link); err != nil {
		if errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) {
			t.Skipf("a symbolic link needs Developer Mode or administrator rights: %v", err)
		}

		t.Fatalf("Symlink(%q, %q) error = %v", pointed, link, err)
	}

	target := versionFolder(t, root, "8.5")
	assertNotJunction(t, link, SetJunction(link, target))

	_, err := ReadJunction(link)
	assertNotJunction(t, link, err)

	if got, err := os.Readlink(link); err != nil || got != pointed {
		t.Errorf("os.Readlink(%q) after SetJunction = %q, %v, want %q untouched", link, got, err, pointed)
	}
}

func TestSetJunction_SwitchesAJunctionThatWindowsMade(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	link := filepath.Join(root, "current")
	first := versionFolder(t, root, "8.4")

	// mklink /J writes a junction the way Windows tools do, like the one
	// the PowerShell phpv left behind.
	out, err := exec.CommandContext(t.Context(), "cmd", "/c", "mklink", "/J", link, first).CombinedOutput()
	if err != nil {
		t.Fatalf("mklink /J %s %s error = %v\n%s", link, first, err, out)
	}

	assertJunction(t, link, first)

	second := versionFolder(t, root, "8.5")
	if err := SetJunction(link, second); err != nil {
		t.Fatalf("SetJunction(%q, %q) error = %v", link, second, err)
	}

	assertJunction(t, link, second)
}

func TestMountPointTarget_ReadsWhatMountPointDataWrites(t *testing.T) {
	t.Parallel()

	for _, target := range []string{`C:\phpv\versions\8.5`, `D:\Program Files\phpv ñandú\8.4`} {
		data, err := mountPointData(target)
		if err != nil {
			t.Fatalf("mountPointData(%q) error = %v", target, err)
		}

		if got, err := mountPointTarget(data); err != nil || got != target {
			t.Errorf("mountPointTarget(mountPointData(%q)) = %q, %v, want %q", target, got, err, target)
		}
	}
}

func TestMountPointTarget_RefusesDataThatRunsPastItsEnd(t *testing.T) {
	t.Parallel()

	data, err := mountPointData(`C:\phpv\versions\8.5`)
	if err != nil {
		t.Fatalf("mountPointData error = %v", err)
	}

	pastTheEnd := slices.Clone(data)
	binary.LittleEndian.PutUint16(pastTheEnd[10:], uint16(len(data)))

	tests := []struct {
		name string
		data []byte
	}{
		{name: "cut_inside_the_header", data: data[:mountPointHeaderSize-1]},
		{name: "cut_inside_the_substitute_name", data: data[:mountPointHeaderSize+4]},
		{name: "substitute_length_past_the_end", data: pastTheEnd},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got, err := mountPointTarget(tc.data); err == nil {
				t.Errorf("mountPointTarget(%v) = %q, want an error", tc.data, got)
			}
		})
	}
}

func TestSetJunction_LeavesNoFolderAtTheLinkWhenTheJunctionCannotBeWritten(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	link := filepath.Join(root, "current")

	// Windows holds the target of a junction in 16 KiB of reparse data at
	// most: a folder far below the root that a path of 4,000 letters
	// reaches is a target that no junction can name, on any volume.
	target := root
	for len(target) < 4500 {
		target = filepath.Join(target, strings.Repeat("a", 200))
	}

	if err := os.MkdirAll(target, 0o750); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", target, err)
	}

	err := SetJunction(link, target)
	if !errors.Is(err, windows.ERROR_INVALID_REPARSE_DATA) {
		t.Errorf("SetJunction(%q, a folder of %d letters) error = %v, want one that matches ERROR_INVALID_REPARSE_DATA", link, len(target), err)
	}

	if _, err := os.Lstat(link); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Lstat(%q) after the failed SetJunction error = %v, want fs.ErrNotExist: no folder at the link", link, err)
	}
}
