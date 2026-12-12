package home

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/phpbuild"
)

// restoreInterrupted puts back each version that an interrupted update left
// without a folder. phpv update sets the old folder aside as
// versions\.prev-<minor>-<random> before it renames the new one in, so a
// run killed between the two leaves the only copy of the version in a
// .prev- folder while versions\<minor> is missing. For each minor version
// in that state, restoreInterrupted renames back the .prev- folder whose
// php.exe has the highest product version, and leaves the others for Clean
// to remove.
//
// A folder without its php.exe, which a removal already started on, is
// never put back. Neither is a link named like one: it is no folder of
// phpv, so restoreInterrupted renames and reads nothing through it. When a
// rename fails, it stops with the error and Clean removes nothing, because
// the folder that waits may be the only copy.
func (h Home) restoreInterrupted() error {
	entries, err := readLeftovers(h.VersionsDir())
	if err != nil {
		return err
	}

	previous := h.previousFolders(entries)

	for _, minor := range slices.Sorted(maps.Keys(previous)) {
		from, to := h.highestPatch(previous[minor]), filepath.Join(h.VersionsDir(), minor)

		if err := h.Rename(from, to); err != nil {
			return fmt.Errorf("put back %s as %s: %w", from, to, err)
		}
	}

	return nil
}

// previousFolders returns, for each minor version that has no entry in
// versions, the .prev- folders of entries that can be put back: real
// folders with a php.exe, in the order of entries.
func (h Home) previousFolders(entries []fs.DirEntry) map[string][]string {
	present := map[string]bool{}
	for _, entry := range entries {
		present[entry.Name()] = true
	}

	previous := map[string][]string{}

	for _, entry := range entries {
		minor, ok := previousMinor(entry.Name())
		path := filepath.Join(h.VersionsDir(), entry.Name())

		// A link is no real folder: IsDir is false for it, junctions included.
		if ok && !present[minor] && entry.IsDir() && hasProgram(path) {
			previous[minor] = append(previous[minor], path)
		}
	}

	return previous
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

// hasProgram reports whether the folder dir holds a php.exe that is a
// regular file.
func hasProgram(dir string) bool {
	info, err := os.Lstat(filepath.Join(dir, "php.exe"))

	return err == nil && info.Mode().IsRegular()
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
