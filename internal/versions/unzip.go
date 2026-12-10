package versions

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// unzip extracts the zip at path, the build of a version, into dir, its
// staging folder. Before it writes anything, it refuses a zip that holds
// an entry whose name leaves dir, like ../php.exe or an absolute path, or
// an entry that is neither a file nor a folder, like a link: it returns
// an *unsafeEntryError. A name the zip holds twice is an error too, so no
// entry writes over another.
func unzip(path, dir string) (err error) {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("open the zip %s: %w", path, err)
	}

	defer func() { err = errors.Join(err, archive.Close()) }()

	for _, file := range archive.File {
		if !isSafe(file) {
			return &unsafeEntryError{zip: path, name: file.Name}
		}
	}

	for _, file := range archive.File {
		if err := extract(file, dir); err != nil {
			return fmt.Errorf("extract %s from %s: %w", file.Name, path, err)
		}
	}

	return nil
}

// isSafe reports whether file is an entry phpv extracts: a file or a
// folder whose name stays inside the folder it goes into, by the rules of
// paths of this system.
func isSafe(file *zip.File) bool {
	mode := file.Mode()
	if !mode.IsRegular() && !mode.IsDir() {
		return false
	}

	return filepath.IsLocal(filepath.FromSlash(strings.TrimSuffix(file.Name, "/")))
}

// extract writes file, a safe entry of a zip, inside dir, with the
// folders above it.
func extract(file *zip.File, dir string) error {
	path := filepath.Join(dir, filepath.FromSlash(file.Name))

	if file.Mode().IsDir() {
		return os.MkdirAll(path, 0o750)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}

	return writeEntry(file, path)
}

// writeEntry copies the content of file into a new file at path. A file
// already there is an error: no entry writes over another.
func writeEntry(file *zip.File, path string) (err error) {
	content, err := file.Open()
	if err != nil {
		return err
	}

	defer func() { err = errors.Join(err, content.Close()) }()

	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, permission(path))
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, content); err != nil {
		return errors.Join(err, out.Close())
	}

	return out.Close()
}

// permission returns the permission of a file of a build. A program, a
// .exe, may run: Windows decides that without the permission, and the
// other systems, where the tests run, need it.
func permission(path string) fs.FileMode {
	if strings.EqualFold(filepath.Ext(path), ".exe") {
		return 0o755
	}

	return 0o644
}
