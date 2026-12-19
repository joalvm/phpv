package home

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The prefixes of Composer set aside. The folder composer becomes
// .old-composer-<random> in the phpv folder, and bin\composer.exe becomes
// .old-composer.exe-<random> in bin. Neither is a name that a command reads
// as Composer again.
const (
	composerAsidePrefix = ".old-composer-"
	launcherAsidePrefix = ".old-composer.exe-"
)

// ComposerAside is Composer set aside: the launcher and the folder composer,
// which holds composer.phar and the global packages, renamed to names that
// no command reads as Composer. Windows lets both be renamed while a
// program runs from them, so a Composer that runs keeps running. A part
// that did not exist is empty, and the zero ComposerAside holds nothing.
type ComposerAside struct {
	// launcher is bin\.old-composer.exe-<random>, or empty when composer.exe
	// did not exist.
	launcher string

	// folder is .old-composer-<random> in the phpv folder, or empty when the
	// folder composer did not exist.
	folder string

	// left hears why Remove leaves a part, as Options.Left says.
	left func(path string, reason error)
}

// SetAsideComposer renames bin\composer.exe, when it exists, to
// bin\.old-composer.exe-<random>, and then the folder composer, when it
// exists, to .old-composer-<random> in the phpv folder. A Composer that
// runs, or a global command that does, makes Windows refuse a rename. When
// the rename of the folder fails, SetAsideComposer renames the launcher back.
// Either way the error is the one of the rename that Windows refused, which
// names its path, and Composer stays as it was. Neither part existing is no
// error: SetAsideComposer sets nothing aside.
func (h Home) SetAsideComposer() (ComposerAside, error) {
	launcher, err := h.setAsidePart(h.LauncherPath(), filepath.Join(h.BinDir(), launcherAsidePrefix+rand.Text()))
	if err != nil {
		return ComposerAside{}, err
	}

	folder, err := h.setAsidePart(h.ComposerDir(), filepath.Join(h.root, composerAsidePrefix+rand.Text()))
	if err != nil {
		if backErr := h.putBack(launcher, h.LauncherPath()); backErr != nil {
			return ComposerAside{}, errors.Join(err, backErr)
		}

		return ComposerAside{}, err
	}

	return ComposerAside{launcher: launcher, folder: folder, left: h.left}, nil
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
