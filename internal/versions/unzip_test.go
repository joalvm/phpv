package versions

import (
	"archive/zip"
	"bytes"
	"errors"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// zipEntry is an entry of a zip that a test writes: its name, its content
// and its mode, where 0 is a regular file. When declared is not 0, the
// header of the entry declares that size, which its content does not have,
// and the content is stored as it is.
type zipEntry struct {
	name     string
	body     string
	mode     fs.FileMode
	declared uint64
}

// writeZip writes a zip at path that holds entries, in their order.
func writeZip(t *testing.T, path string, entries ...zipEntry) {
	t.Helper()

	var data bytes.Buffer

	archive := zip.NewWriter(&data)

	for _, entry := range entries {
		file, err := createEntry(archive, entry)
		if err != nil {
			t.Fatalf("add %s to the zip: %v", entry.name, err)
		}

		if _, err := file.Write([]byte(entry.body)); err != nil {
			t.Fatalf("write %s in the zip: %v", entry.name, err)
		}
	}

	if err := archive.Close(); err != nil {
		t.Fatalf("close the zip: %v", err)
	}

	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatalf("write the zip %s: %v", path, err)
	}
}

// createEntry adds entry to archive and returns the writer of its content.
func createEntry(archive *zip.Writer, entry zipEntry) (io.Writer, error) {
	if entry.declared != 0 {
		return archive.CreateRaw(&zip.FileHeader{
			Name:               entry.name,
			Method:             zip.Store,
			CRC32:              crc32.ChecksumIEEE([]byte(entry.body)),
			CompressedSize64:   uint64(len(entry.body)),
			UncompressedSize64: entry.declared,
		})
	}

	header := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
	if entry.mode != 0 {
		header.SetMode(entry.mode)
	}

	return archive.CreateHeader(header)
}

// emptyFolder returns a new empty folder, inside a folder of its own, so
// a test can check that nothing lands beside it.
func emptyFolder(t *testing.T) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), ".tmp-8.5")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	return dir
}

func TestUnzip_ExtractsTheFilesAndFoldersOfABuild(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "build ñ.zip")
	writeZip(t, path,
		zipEntry{name: "php.exe", body: "a program"},
		zipEntry{name: "ext/", mode: fs.ModeDir | 0o755},
		zipEntry{name: "ext/php_curl.dll", body: "a DLL"},
		zipEntry{name: "lib/enchant/", mode: fs.ModeDir | 0o755},
		zipEntry{name: "dev/php8.lib", body: "a library in a folder that has no entry of its own"},
	)

	dir := emptyFolder(t)
	if err := unzip(path, dir, defaultMaxBuildSize); err != nil {
		t.Fatalf("unzip(%q) error = %v", path, err)
	}

	for name, want := range map[string]string{
		"php.exe":          "a program",
		"ext/php_curl.dll": "a DLL",
		"dev/php8.lib":     "a library in a folder that has no entry of its own",
	} {
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil || string(got) != want {
			t.Errorf("after unzip, %s holds %q, %v, want %q", name, got, err, want)
		}
	}

	if info, err := os.Stat(filepath.Join(dir, "lib", "enchant")); err != nil || !info.IsDir() {
		t.Errorf("after unzip, lib/enchant is %v, %v, want a folder", info, err)
	}
}

func TestUnzip_LetsAProgramRun(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("Windows runs a .exe without an execute permission")
	}

	path := filepath.Join(t.TempDir(), "build.zip")
	writeZip(t, path, zipEntry{name: "php.exe", body: "a program"}, zipEntry{name: "php.ini-development", body: "[PHP]"})

	dir := emptyFolder(t)
	if err := unzip(path, dir, defaultMaxBuildSize); err != nil {
		t.Fatalf("unzip(%q) error = %v", path, err)
	}

	for name, executable := range map[string]bool{"php.exe": true, "php.ini-development": false} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || (info.Mode().Perm()&0o100 != 0) != executable {
			t.Errorf("after unzip, %s has mode %v, %v, want an execute permission %v", name, info.Mode(), err, executable)
		}
	}
}

func TestUnzip_RefusesAnEntryThatLeavesTheFolderBeforeItWritesAnything(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		entry zipEntry
	}{
		{name: "parent", entry: zipEntry{name: "../escape.txt", body: "out"}},
		{name: "parent_inside_a_path", entry: zipEntry{name: "ext/../../escape.txt", body: "out"}},
		{name: "absolute", entry: zipEntry{name: "/escape.txt", body: "out"}},
		{name: "empty_name", entry: zipEntry{name: "", body: "out"}},
		{name: "link", entry: zipEntry{name: "ext/link", body: "../../escape.txt", mode: fs.ModeSymlink | 0o777}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "build.zip")
			writeZip(t, path, zipEntry{name: "php.exe", body: "a program"}, tc.entry)

			dir := emptyFolder(t)
			err := unzip(path, dir, defaultMaxBuildSize)

			unsafe, ok := errors.AsType[*unsafeEntryError](err)
			if !ok || unsafe.name != tc.entry.name {
				t.Errorf("unzip of a zip with %q error = %v, want an *unsafeEntryError that names it", tc.entry.name, err)
			}

			assertEmpty(t, dir)

			if _, err := os.Lstat(filepath.Join(filepath.Dir(dir), "escape.txt")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("unzip of a zip with %q wrote escape.txt beside the folder: %v", tc.entry.name, err)
			}
		})
	}
}

func TestUnzip_ReportsAZipItCannotRead(t *testing.T) {
	t.Parallel()

	broken := filepath.Join(t.TempDir(), "broken.zip")
	writeFile(t, broken, "not a zip")

	duplicated := filepath.Join(t.TempDir(), "duplicated.zip")
	writeZip(t, duplicated, zipEntry{name: "php.exe", body: "one"}, zipEntry{name: "php.exe", body: "two"})

	for _, path := range []string{broken, duplicated, filepath.Join(t.TempDir(), "missing.zip")} {
		if err := unzip(path, emptyFolder(t), defaultMaxBuildSize); err == nil {
			t.Errorf("unzip(%q) error = nil, want an error", path)
		}
	}
}

// assertEmpty fails unless dir holds nothing.
func assertEmpty(t *testing.T, dir string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Errorf("%s holds %v, %v, want nothing", dir, entries, err)
	}
}
