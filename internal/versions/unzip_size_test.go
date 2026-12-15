package versions

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// zipBound is the bound that the tests of this file give unzip.
const zipBound = 1 << 10

// unpackedBytes returns the size of every file below dir, added up.
func unpackedBytes(t *testing.T, dir string) int64 {
	t.Helper()

	var total int64

	err := filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		info, err := entry.Info()
		total += info.Size()

		return err
	})
	if err != nil {
		t.Fatalf("measure %s: %v", dir, err)
	}

	return total
}

func TestUnzip_StopsAtTheBoundWhateverTheZipSaysOfItself(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		entries []zipEntry
	}{
		{name: "entries_that_add_up_to_more", entries: []zipEntry{
			{name: "php.exe", body: strings.Repeat("a", 600)},
			{name: "ext/php_curl.dll", body: strings.Repeat("b", 600)},
			{name: "ext/php_zip.dll", body: strings.Repeat("c", 600)},
		}},
		{name: "small_zip_that_unpacks_to_far_more", entries: []zipEntry{
			{name: "php.exe", body: strings.Repeat("\x00", 64*zipBound)},
		}},
		{name: "entry_declared_smaller_than_its_content", entries: []zipEntry{
			{name: "php.exe", body: strings.Repeat("a", 600)},
			{name: "ext/php_curl.dll", body: strings.Repeat("b", 3*zipBound), declared: 700},
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "build.zip")
			writeZip(t, path, tc.entries...)

			dir := emptyFolder(t)
			err := unzip(path, dir, zipBound)

			if tooLarge, ok := errors.AsType[*buildTooLargeError](err); !ok || tooLarge.zip != path || tooLarge.bound != zipBound {
				t.Errorf("unzip() error = %v, want a *buildTooLargeError of %s with the bound %d", err, path, zipBound)
			}

			if written := unpackedBytes(t, dir); written > zipBound {
				t.Errorf("unzip() wrote %d bytes, want no more than the bound %d", written, zipBound)
			}
		})
	}
}

func TestUnzip_ExtractsAZipOfExactlyTheBound(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "build.zip")
	writeZip(t, path,
		zipEntry{name: "php.exe", body: strings.Repeat("a", 600)},
		zipEntry{name: "ext/php_curl.dll", body: strings.Repeat("b", zipBound-600)},
	)

	dir := emptyFolder(t)
	if err := unzip(path, dir, zipBound); err != nil {
		t.Fatalf("unzip() of a zip that unpacks to exactly %d bytes error = %v", zipBound, err)
	}

	if written := unpackedBytes(t, dir); written != zipBound {
		t.Errorf("unzip() wrote %d bytes, want %d", written, zipBound)
	}

	if _, err := os.Stat(filepath.Join(dir, "ext", "php_curl.dll")); err != nil {
		t.Errorf("after unzip, ext/php_curl.dll: %v", err)
	}
}
