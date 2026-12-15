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

	"github.com/joalvm/phpv/internal/platform"
)

// unzip extracts the zip at path, the build of a version, into dir, its
// staging folder. Before it writes anything, it refuses a zip that holds
// an entry whose name leaves dir, like ../php.exe or an absolute path, or
// an entry that is neither a file nor a folder, like a link: it returns
// an *unsafeEntryError. A name the zip holds twice is an error too, so no
// entry writes over another.
//
// Whatever sizes the zip declares, unzip counts the bytes it writes, and
// stops as soon as they pass bound, with a *buildTooLargeError: a zip that
// holds little can unpack to far more than a build is.
func unzip(path, dir string, bound int64) (err error) {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("open the zip %s: %w", path, err)
	}

	defer func() { err = errors.Join(err, archive.Close()) }()

	targets, err := targetsOf(archive.File, path, dir)
	if err != nil {
		return err
	}

	allowance := &budget{zip: path, bound: bound, left: bound}

	for i, file := range archive.File {
		if err := extract(file, targets[i], allowance); err != nil {
			return fmt.Errorf("extract %s from %s: %w", file.Name, path, err)
		}
	}

	return nil
}

// targetsOf returns the path inside dir of each entry of files, the
// entries of the zip at zipPath. It refuses an entry whose name leaves
// dir by the rules of paths of this system, and an entry that is neither
// a file nor a folder.
func targetsOf(files []*zip.File, zipPath, dir string) ([]string, error) {
	targets := make([]string, 0, len(files))

	for _, file := range files {
		name := filepath.FromSlash(strings.TrimSuffix(file.Name, "/"))
		if !filepath.IsLocal(name) {
			return nil, &unsafeEntryError{zip: zipPath, name: file.Name}
		}

		if mode := file.Mode(); !mode.IsRegular() && !mode.IsDir() {
			return nil, &unsafeEntryError{zip: zipPath, name: file.Name}
		}

		targets = append(targets, filepath.Join(dir, name))
	}

	return targets, nil
}

// extract writes file, an entry of a zip, at path, with the folders above
// it, and takes what it writes from allowance.
func extract(file *zip.File, path string, allowance *budget) error {
	if file.Mode().IsDir() {
		return os.MkdirAll(path, 0o750)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}

	return writeEntry(file, path, allowance)
}

// writeEntry copies the content of file into a new file at path. A file
// already there is an error: no entry writes over another. Any entry may
// be a program that runs next, so each one goes through
// platform.CreateFile.
func writeEntry(file *zip.File, path string, allowance *budget) (err error) {
	content, err := file.Open()
	if err != nil {
		return err
	}

	defer func() { err = errors.Join(err, content.Close()) }()

	return platform.CreateFile(path, permission(path), &entryReader{src: content, budget: allowance})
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

// budget is what unzip may still write: the bound of the zip, less what
// its entries wrote already.
type budget struct {
	zip   string
	bound int64
	left  int64
}

// entryReader reads an entry of a zip and takes each byte it reads from
// the budget that every entry of the zip shares.
type entryReader struct {
	src    io.Reader
	budget *budget
}

// Read reads the entry. It asks for one byte more than the budget has
// left, so a zip that unpacks to more is seen, and one that unpacks to
// exactly the bound is not an error. The byte past the bound never comes
// out, so no more than the bound is ever written.
func (r *entryReader) Read(p []byte) (int, error) {
	if int64(len(p)) > r.budget.left+1 {
		p = p[:r.budget.left+1]
	}

	n, err := r.src.Read(p)
	if int64(n) > r.budget.left {
		n = int(r.budget.left)
		r.budget.left = 0

		return n, &buildTooLargeError{zip: r.budget.zip, bound: r.budget.bound}
	}

	r.budget.left -= int64(n)

	return n, err
}
