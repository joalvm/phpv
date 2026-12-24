package home

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/phpbuild"
)

// restoreInterrupted puts back each version that an interrupted run left
// without its php.exe. phpv update sets the old folder aside as
// versions\.prev-<minor>-<random> before it renames the new one in, and a
// repair gives that name to the new one before it sets the damaged one aside
// (Staging.Secure), so a run killed between the two leaves the only good copy
// of the version in a .prev- folder while versions\<minor> is missing. For
// each minor version whose folder is missing or empty, restoreInterrupted
// renames back the .prev- folder whose php.exe has the highest product
// version, after it removes the empty folder, and leaves the others for Clean
// to remove.
//
// A folder without its php.exe, which a removal already started on, is
// never put back. Neither is a link named like one: it is no folder of
// phpv, so restoreInterrupted renames and reads nothing through it. It
// returns why each folder that Windows did not let it put back stays, by the
// path of that folder.
func (h Home) restoreInterrupted() (map[string]error, error) {
	entries, err := readLeftovers(h.VersionsDir())
	if err != nil {
		return nil, err
	}

	previous := h.previousFolders(entries)
	kept := map[string]error{}

	for _, minor := range slices.Sorted(maps.Keys(previous)) {
		to := filepath.Join(h.VersionsDir(), minor)
		if !makeRoom(to) {
			continue
		}

		from := h.highestPatch(previous[minor])
		if err := h.Rename(from, to); err != nil {
			kept[from] = fmt.Errorf("put back %s as %s: %w", from, to, err)
		}
	}

	return kept, nil
}

// makeRoom removes the folder at path when it is empty, and reports whether
// nothing is left there. A folder with anything inside, a link and a
// file stay, and so does an empty folder that another program holds.
func makeRoom(path string) bool {
	info, err := os.Lstat(path)
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}

	// os.Remove deletes no folder with entries, so the check is its own.
	return info.IsDir() && os.Remove(path) == nil
}

// previousFolders returns, for each minor version, the .prev- folders of
// entries that hold a version: real folders with a php.exe, in the order of
// entries.
func (h Home) previousFolders(entries []fs.DirEntry) map[string][]string {
	previous := map[string][]string{}

	for _, entry := range entries {
		minor, ok := previousMinor(entry.Name())
		path := filepath.Join(h.VersionsDir(), entry.Name())

		// A link is no real folder: IsDir is false for it, junctions included.
		if ok && entry.IsDir() && hasProgram(path) {
			previous[minor] = append(previous[minor], path)
		}
	}

	return previous
}

// isOnlyCopy reports whether the set-aside folder at path may be the only
// copy of its version: a .prev- folder with a php.exe while the folder of
// its version has none.
func (h Home) isOnlyCopy(path string, entry fs.DirEntry) bool {
	minor, ok := previousMinor(entry.Name())
	if !ok || !entry.IsDir() || !hasProgram(path) {
		return false
	}

	version := filepath.Join(h.VersionsDir(), minor)
	info, err := os.Lstat(version)

	return err != nil || !info.IsDir() || !hasProgram(version)
}

// previousMinor returns the minor version of a folder named
// .prev-<minor>-<random>, and false for any other name.
func previousMinor(name string) (string, bool) {
	rest, ok := strings.CutPrefix(name, previousPrefix)
	if !ok {
		return "", false
	}

	minor, random, found := strings.Cut(rest, "-")

	return minor, found && random != "" && ValidateMinor(minor) == nil
}

// highestPatch returns the folder of dirs whose php.exe has the highest
// product version, compared as numbers: 8.5.12 is newer than 8.5.9. A
// product version that cannot be read ranks lowest, and the first of two
// equal ones wins, so the choice never depends on a map. dirs is not empty.
func (h Home) highestPatch(dirs []string) string {
	best, bestVersion, bestKnown := "", phpbuild.Version{}, false

	for _, dir := range dirs {
		version, known := h.patchOf(dir)

		if best == "" || known && (!bestKnown || version.Compare(bestVersion) > 0) {
			best, bestVersion, bestKnown = dir, version, known
		}
	}

	return best
}

// patchOf returns the patch of the php.exe in dir, and false when its
// product version cannot be read or is no patch release.
func (h Home) patchOf(dir string) (phpbuild.Version, bool) {
	text, err := h.productVersion(filepath.Join(dir, "php.exe"))
	if err != nil {
		return phpbuild.Version{}, false
	}

	version, err := phpbuild.ParseVersion(text)

	return version, err == nil
}
