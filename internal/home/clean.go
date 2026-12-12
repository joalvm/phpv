package home

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/joalvm/phpv/internal/platform"
)

// Clean removes what earlier runs left in the phpv folder. First, it puts
// back what an interrupted update took away: restoreInterrupted renames a
// .prev-<minor>-* folder back to versions\<minor> when that version has no
// folder, so no run removes the only copy of a version. Then it removes
// each set-aside folder of versions, .old-* and .prev-*, the way
// Aside.Remove does, and each entry whose name starts with .tmp-, like a
// staging folder, a zip, a temporary download or a file that a write left
// before its rename, in versions, in each version folder, in config, in
// composer and in bin. It returns the set-aside folders that a program
// still runs from, which a later run removes. A temporary entry that
// another program holds open stays too, and is no error: the write it
// belongs to is still going on. Nothing else changes, current included, and
// a missing folder leaves nothing to clean. When a folder cannot be put
// back, Clean returns the error and removes nothing.
func (h Home) Clean() ([]string, error) {
	if err := h.restoreInterrupted(); err != nil {
		return nil, err
	}

	inUse, err := h.cleanVersions()

	errs := []error{err}
	for _, dir := range []string{h.ConfigDir(), h.ComposerDir(), h.BinDir()} {
		errs = append(errs, removeTemporaries(dir))
	}

	return inUse, errors.Join(errs...)
}

// cleanVersions removes the leftovers of versions and the temporary files
// of each version folder, and returns the set-aside folders still in use.
func (h Home) cleanVersions() ([]string, error) {
	entries, err := readLeftovers(h.VersionsDir())
	if err != nil {
		return nil, err
	}

	var (
		inUse []string
		errs  []error
	)

	for _, entry := range entries {
		path := filepath.Join(h.VersionsDir(), entry.Name())

		used, err := removeLeftover(path, entry)
		if err != nil {
			errs = append(errs, err)
		}

		if used {
			inUse = append(inUse, path)
		}
	}

	return inUse, errors.Join(errs...)
}

// removeLeftover removes the entry of versions at path when its name marks
// what an earlier run left, or the temporary files inside it when it is a
// version folder, and reports whether a program still runs from path. A
// link named like a version is no version folder, so Clean never reaches
// outside the phpv folder through one.
func removeLeftover(path string, entry fs.DirEntry) (bool, error) {
	name := entry.Name()

	switch {
	case isTemporary(name):
		return false, removeTemporary(path)
	case isSetAside(name):
		removed, err := Aside{path: path}.Remove()

		return !removed && err == nil, err
	case entry.IsDir() && ValidateMinor(name) == nil:
		return false, removeTemporaries(path)
	default:
		return false, nil
	}
}

// removeTemporaries removes each temporary entry of dir, like the file
// that a write leaves when its process is killed before the rename. A
// missing dir is no error.
func removeTemporaries(dir string) error {
	entries, err := readLeftovers(dir)
	if err != nil {
		return err
	}

	var errs []error

	for _, entry := range entries {
		if isTemporary(entry.Name()) {
			errs = append(errs, removeTemporary(filepath.Join(dir, entry.Name())))
		}
	}

	return errors.Join(errs...)
}

// removeTemporary removes the temporary entry at path. An entry that
// another program holds is no error: Windows deletes no file while a handle
// holds it without delete sharing, as the copy of a launcher that another
// phpv is writing into bin is held, so the entry stays for a later run and
// no command fails for a copy that is not its own.
func removeTemporary(path string) error {
	err := os.RemoveAll(path)
	if platform.IsBusy(err) {
		return nil
	}

	return err
}

// isSetAside reports whether name marks a version folder set aside, by an
// uninstall or by an update.
func isSetAside(name string) bool {
	return strings.HasPrefix(name, oldPrefix) || strings.HasPrefix(name, previousPrefix)
}

// isTemporary reports whether name marks an entry that phpv writes before
// it renames it into place, or removes when a step fails.
func isTemporary(name string) bool {
	return strings.HasPrefix(name, ".tmp-")
}

// readLeftovers returns the entries of dir, and none when dir is missing.
func readLeftovers(dir string) ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("list the leftovers of %s: %w", dir, err)
	}

	return entries, nil
}
