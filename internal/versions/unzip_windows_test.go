package versions

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestUnzip_RefusesAWindowsNameThatLeavesTheFolder(t *testing.T) {
	t.Parallel()

	names := map[string]string{
		"backslash_parent": `..\escape.txt`,
		"drive":            "C:/escape.txt",
		"drive_relative":   "C:escape.txt",
		"share":            `\\server\share\escape.txt`,
		"device":           "NUL",
		"device_in_ext":    "ext/CON",
	}

	for name, entry := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "build.zip")
			writeZip(t, path, zipEntry{name: entry, body: "out"})

			dir := emptyFolder(t)

			if _, ok := errors.AsType[*unsafeEntryError](unzip(path, dir, defaultMaxBuildSize)); !ok {
				t.Errorf("unzip of a zip with %q gave no *unsafeEntryError", entry)
			}

			assertEmpty(t, dir)
		})
	}
}
