package home

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/joalvm/phpv/internal/platform"
)

// errOnlyCopy is why Clean leaves a .prev- folder with a php.exe while its
// version has none.
var errOnlyCopy = errors.New("may be the only copy of its version")

// errYoung is why Clean leaves a temporary entry of bin: it was written a
// moment ago, so another phpv may still be writing it before its rename.
var errYoung = errors.New("too young to remove: another phpv may still be writing it")

// Clean removes what earlier runs left in the phpv folder. First, it puts
// back what an interrupted update took away: restoreInterrupted renames a
// .prev-<minor>-* folder back to versions\<minor> when the folder of that
// version is missing or empty. A .prev- folder with a php.exe stays while
// its version has none, so no run removes the only copy of a version. Then
// it removes
// each set-aside folder of versions, .old-* and .prev-*, the way
// Aside.Remove does, and Composer set aside, as ComposerAside.Remove does:
// each .old-composer-* of the phpv folder and each .old-composer.exe-* of
// bin. It removes each entry whose name starts with .tmp-, like a staging
// folder, a zip, a temporary download or a file that a write left before
// its rename, in versions, in each version folder, in config, in composer
// and in bin. It returns the set-aside entries that a program still uses,
// which a later run removes.
//
// A temporary entry stays when another program holds it open, which is no
// error: the write it belongs to is still going on. One of bin stays too
// while it is younger than Options.TempAge, because another phpv writes
// there without the lock, the copy of its launcher and its own phpv.exe,
// and renames them a moment later; the other folders are written under the
// lock. Options.Left hears of each entry that stays, a set-aside folder
// included, and why. Nothing else changes, current included, and a missing
// folder leaves nothing to clean. A folder that Windows does not let Clean
// put back stays, Options.Left hears why, and it is no error.
func (h Home) Clean() ([]string, error) {
	kept, err := h.restoreInterrupted()
	if err != nil {
		return nil, err
	}

	inUse, err := h.cleanVersions(kept)
	composerInUse, composerErr := h.cleanComposerAside()

	errs := []error{err, composerErr}
	for _, dir := range []string{h.ConfigDir(), h.ComposerDir()} {
		errs = append(errs, h.removeTemporaries(dir, 0))
	}

	errs = append(errs, h.removeTemporaries(h.BinDir(), h.tempAge))

	return append(inUse, composerInUse...), errors.Join(errs...)
}

// cleanVersions removes the leftovers of versions and the temporary files
// of each version folder, and returns the set-aside folders still in use.
// kept says why restoreInterrupted did not put a folder back.
func (h Home) cleanVersions(kept map[string]error) ([]string, error) {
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

		if h.isOnlyCopy(path, entry) {
			h.left(path, cmp.Or(kept[path], errOnlyCopy))

			continue
		}

		used, err := h.removeLeftover(path, entry)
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
// version folder, and reports whether path is a set-aside folder that a
// program still uses. A link named like a version is no version folder, so
// Clean never reaches outside the phpv folder through one.
func (h Home) removeLeftover(path string, entry fs.DirEntry) (bool, error) {
	name := entry.Name()

	switch {
	case isTemporary(name):
		return false, h.removeTemporary(path)
	case isSetAside(name):
		return !Aside{path: path, left: h.left}.Remove(), nil
	case entry.IsDir() && ValidateMinor(name) == nil:
		return false, h.removeTemporaries(path, 0)
	default:
		return false, nil
	}
}

// removeTemporaries removes each temporary entry of dir that is at least
// minAge old, like the file that a write leaves when its process is killed
// before the rename. A younger entry stays, and a zero minAge keeps none. A
// missing dir is no error.
func (h Home) removeTemporaries(dir string, minAge time.Duration) error {
	entries, err := readLeftovers(dir)
	if err != nil {
		return err
	}

	var errs []error

	for _, entry := range entries {
		if !isTemporary(entry.Name()) {
			continue
		}

		path := filepath.Join(dir, entry.Name())

		young, err := isYounger(entry, minAge)
		if err != nil {
			errs = append(errs, err)

			continue
		}

		if young {
			h.left(path, errYoung)

			continue
		}

		errs = append(errs, h.removeTemporary(path))
	}

	return errors.Join(errs...)
}

// isYounger reports whether entry was modified less than age ago. An entry
// that is gone is no younger than anything: another phpv renamed it into
// place, or removed it, since the folder was listed.
func isYounger(entry fs.DirEntry, age time.Duration) (bool, error) {
	if age == 0 {
		return false, nil
	}

	info, err := entry.Info()
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("read the age of %s: %w", entry.Name(), err)
	}

	return time.Since(info.ModTime()) < age, nil
}

// removeTemporary removes the temporary entry at path. An entry that
// another program holds is no error: Windows deletes no file while a handle
// holds it without delete sharing, as the copy of a launcher that another
// phpv is writing into bin is held, so the entry stays for a later run, Left
// hears of it, and no command fails for a copy that is not its own.
func (h Home) removeTemporary(path string) error {
	err := os.RemoveAll(path)
	if platform.IsBusy(err) {
		h.left(path, err)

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
