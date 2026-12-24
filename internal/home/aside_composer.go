package home

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The prefixes of Composer set aside. What the folder composer holds goes to
// a folder .old-composer-<random> of the phpv folder, and bin\composer.exe
// becomes .old-composer.exe-<random> in bin. Neither is a name that a command
// reads as Composer again.
const (
	composerAsidePrefix = ".old-composer-"
	launcherAsidePrefix = ".old-composer.exe-"
)

// ComposerAside is Composer set aside: the launcher, and what the folder
// composer held, like composer.phar and the global packages, renamed to names
// that no command reads as Composer. The files of the folder that hold the
// credentials of the user, auth.json and config.json, are no part of it: they
// never move. Windows lets the launcher be renamed while a program runs from
// it, so a Composer that runs keeps running. A part that did not exist is
// empty, and the zero ComposerAside holds nothing.
type ComposerAside struct {
	// launcher is bin\.old-composer.exe-<random>, or empty when composer.exe
	// did not exist.
	launcher string

	// folder is .old-composer-<random> in the phpv folder, or empty when
	// nothing of the folder composer left.
	folder string

	// kept are the names of the files of the folder composer that stay.
	kept []string

	// left hears why Remove leaves a part, as Options.Left says.
	left func(path string, reason error)
}

// SetAsideComposer renames bin\composer.exe, when it exists, to
// bin\.old-composer.exe-<random>, and then each entry of the folder composer,
// but for the files auth.json and config.json, into a new folder
// .old-composer-<random> of the phpv folder. A folder composer with neither
// file is removed. A Composer that runs, or a global command that does, makes
// Windows refuse a rename: SetAsideComposer then puts back all that it moved,
// and the error is the one of that rename, which names its path, so Composer
// stays as it was. Neither part existing is no error: SetAsideComposer sets
// nothing aside.
func (h Home) SetAsideComposer() (ComposerAside, error) {
	launcher, err := h.setAsidePart(h.LauncherPath(), filepath.Join(h.BinDir(), launcherAsidePrefix+rand.Text()))
	if err != nil {
		return ComposerAside{}, err
	}

	folder, kept, err := h.setAsideFolder()
	if err != nil {
		return ComposerAside{}, errors.Join(err, h.putBack(launcher, h.LauncherPath()))
	}

	return ComposerAside{launcher: launcher, folder: folder, kept: kept, left: h.left}, nil
}

// HasComposer reports whether Composer left anything that SetAsideComposer
// moves: bin\composer.exe, or an entry of the folder composer besides the
// credentials of the user.
func (h Home) HasComposer() (bool, error) {
	_, err := os.Lstat(h.LauncherPath())
	if err == nil {
		return true, nil
	}

	if !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("look for %s: %w", h.LauncherPath(), err)
	}

	leaving, _, err := h.composerEntries()

	return len(leaving) > 0, err
}

// composerEntries returns the names of the entries of the folder composer, in
// their order: those that leave with Composer, and the files that hold the
// credentials of the user, which stay. Both are empty, not nil, when there is
// no folder.
func (h Home) composerEntries() (leaving, kept []string, err error) {
	leaving, kept = []string{}, []string{}

	entries, err := os.ReadDir(h.ComposerDir())
	if errors.Is(err, fs.ErrNotExist) {
		return leaving, kept, nil
	}

	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", h.ComposerDir(), err)
	}

	for _, entry := range entries {
		if holdsCredentials(entry) {
			kept = append(kept, entry.Name())
		} else {
			leaving = append(leaving, entry.Name())
		}
	}

	slices.SortFunc(kept, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })

	return leaving, kept, nil
}

// holdsCredentials reports whether entry of the folder composer is one of the
// files where Composer keeps what the user signs in with: auth.json and
// config.json, whatever their case, as Windows reads them.
func holdsCredentials(entry fs.DirEntry) bool {
	name := entry.Name()

	return !entry.IsDir() && (strings.EqualFold(name, "auth.json") || strings.EqualFold(name, "config.json"))
}

// setAsideFolder takes out of the folder composer all but the credentials,
// and returns where that went and what stayed. A folder that keeps nothing is
// removed. On an error, all is where it was.
func (h Home) setAsideFolder() (aside string, kept []string, err error) {
	leaving, kept, err := h.composerEntries()
	if err != nil {
		return "", nil, err
	}

	if len(leaving) > 0 {
		aside = filepath.Join(h.root, composerAsidePrefix+rand.Text())
		if err := h.moveEntries(leaving, aside); err != nil {
			return "", nil, err
		}
	}

	if len(kept) == 0 {
		h.removeEmpty(h.ComposerDir())
	}

	return aside, kept, nil
}

// moveEntries creates the folder aside, and renames into it each of names,
// which are entries of the folder composer. When Windows refuses one, it puts
// the earlier ones back and removes aside.
func (h Home) moveEntries(names []string, aside string) error {
	if err := os.Mkdir(aside, 0o750); err != nil {
		return fmt.Errorf("create %s: %w", aside, err)
	}

	for i, name := range names {
		if err := h.Rename(filepath.Join(h.ComposerDir(), name), filepath.Join(aside, name)); err != nil {
			return errors.Join(err, h.moveBack(names[:i], aside))
		}
	}

	return nil
}

// moveBack renames each of names from the folder aside back into the folder
// composer, and removes aside once it is empty. What cannot go back stays
// aside, where Clean removes it.
func (h Home) moveBack(names []string, aside string) error {
	var failed []error

	for _, name := range names {
		failed = append(failed, h.putBack(filepath.Join(aside, name), filepath.Join(h.ComposerDir(), name)))
	}

	h.removeEmpty(aside)

	return errors.Join(failed...)
}

// removeEmpty removes the folder at path when it is there and holds nothing.
// One that stays, as one that a terminal has as its current folder, is no
// error: Options.Left hears of it.
func (h Home) removeEmpty(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		h.left(path, err)
	}
}

// setAsidePart renames path to to and returns to, or an empty path when
// there is nothing at path.
func (h Home) setAsidePart(path, to string) (string, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf("look for %s: %w", path, err)
	}

	if err := h.Rename(path, to); err != nil {
		return "", err
	}

	return to, nil
}

// putBack renames the part at from, which SetAsideComposer set aside, back
// to path. Nothing is put back when from is empty. The error says that the
// part stays aside, where Clean removes it.
func (h Home) putBack(from, path string) error {
	if from == "" {
		return nil
	}

	if err := h.Rename(from, path); err != nil {
		return fmt.Errorf("put %s back: %w", path, err)
	}

	return nil
}

// Kept returns the names of the files of the folder composer that stayed, in
// alphabetical order: an empty list, never nil, when there were none.
func (a ComposerAside) Kept() []string {
	return append([]string{}, a.kept...)
}

// Remove deletes each part that was set aside the way Windows allows while a
// program may still use it: the launcher, which is a program, and the folder
// as Aside.Remove deletes one. A part that Windows refuses to delete stays
// for the process that holds it, and does not keep the other part: a
// Composer that runs from the launcher holds nothing of a folder that could
// be renamed. It reports whether everything is gone. A part that stays is no
// error for the command, which did its work before: Options.Left hears of
// it, and the next Clean removes it once it is free.
func (a ComposerAside) Remove() bool {
	gone := a.launcher == "" || removeAsideProgram(a.launcher, a.left)

	if a.folder != "" && !(Aside{path: a.folder, left: a.left}).Remove() {
		gone = false
	}

	return gone
}

// removeAsideProgram deletes the program at path, and reports whether it is
// gone. A program that a process runs, or holds, stays: left hears of it.
func removeAsideProgram(path string, left func(path string, reason error)) bool {
	if err := removeProgram(path); err != nil {
		left(path, err)

		return false
	}

	return true
}

// cleanComposerAside removes each .old-composer.exe-* of bin and each
// .old-composer-* of the phpv folder, as ComposerAside.Remove removes them,
// and returns those that a program still uses: Options.Left heard of each.
func (h Home) cleanComposerAside() ([]string, error) {
	var inUse []string

	bin, binErr := readLeftovers(h.BinDir())

	for _, entry := range bin {
		path := filepath.Join(h.BinDir(), entry.Name())
		if strings.HasPrefix(entry.Name(), launcherAsidePrefix) && !removeAsideProgram(path, h.left) {
			inUse = append(inUse, path)
		}
	}

	root, rootErr := readLeftovers(h.root)

	for _, entry := range root {
		path := filepath.Join(h.root, entry.Name())
		if strings.HasPrefix(entry.Name(), composerAsidePrefix) && !(Aside{path: path, left: h.left}).Remove() {
			inUse = append(inUse, path)
		}
	}

	return inUse, errors.Join(binErr, rootErr)
}
