//go:build !windows

package platform

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestSetJunction_SwapsASymbolicLinkAndLeavesNothingBeside(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	versions := filepath.Join(root, "versions")
	link := filepath.Join(root, "current")

	for _, minor := range []string{"8.4", "8.5"} {
		target := versionFolder(t, versions, minor)

		if err := SetJunction(link, target); err != nil {
			t.Fatalf("SetJunction(%q, %q) error = %v", link, target, err)
		}

		if got := modeType(t, link); got != fs.ModeSymlink {
			t.Errorf("type of %s = %v, want a symbolic link", link, got)
		}

		if got, err := os.Readlink(link); err != nil || got != target {
			t.Errorf("os.Readlink(%q) = %q, %v, want %q", link, got, err, target)
		}
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("ReadDir(%q) error = %v", root, err)
	}

	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	if diff := cmp.Diff([]string{"current", "versions"}, names); diff != "" {
		t.Errorf("entries of %s after a switch (-want +got):\n%s", root, diff)
	}
}
