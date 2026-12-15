package home

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/joalvm/phpv/internal/platform"
)

// The prefixes of the folders set aside. A removal starts on an .old-
// folder, which is never a version again. An update sets the old patch
// aside under .prev-, because the folder is the only copy of the version
// until the new patch moves in: Clean puts it back when that never happens.
const (
	oldPrefix      = ".old-"
	previousPrefix = ".prev-"
)

// Aside is a version folder set aside: renamed to
// versions\.old-<minor>-<random> or versions\.prev-<minor>-<random>, names
// no command reads as a version. Windows lets a folder be renamed while a
// program runs from it, so a php.exe started from the version keeps
// running.
type Aside struct {
	path string

	// left hears why Remove leaves the folder, as Options.Left says.
	left func(path string, reason error)
}

// SetAside renames the folder of a minor version, like 8.5, to
// versions\.old-<minor>-<random>, out of the way of its removal. A missing
// version is an error that matches fs.ErrNotExist. When Windows refuses the
// rename, as when a terminal has its current folder inside the version,
// SetAside tries again as platform.Rename does, then returns an
// *InUseError and the folder stays in place.
func (h Home) SetAside(minor string) (Aside, error) {
	return h.setAside(minor, oldPrefix)
}

// SetAsidePrevious sets the folder of a minor version aside, as SetAside
// does, but to versions\.prev-<minor>-<random>, out of the way of its next
// patch. Until the new patch moves in, that folder is the only copy of the
// version: Clean renames it back to versions\<minor> when an interrupted
// update left the version without a folder.
func (h Home) SetAsidePrevious(minor string) (Aside, error) {
	return h.setAside(minor, previousPrefix)
}

// setAside renames the folder of minor to versions\<prefix><minor>-<random>.
func (h Home) setAside(minor, prefix string) (Aside, error) {
	version, err := h.VersionPath(minor)
	if err != nil {
		return Aside{}, err
	}

	aside := Aside{path: filepath.Join(h.VersionsDir(), prefix+minor+"-"+rand.Text()), left: h.left}

	err = platform.Rename(version, aside.path)
	if errors.Is(err, fs.ErrNotExist) {
		return Aside{}, fmt.Errorf("set aside %s: %w", version, err)
	}

	// A process working inside the folder makes Windows fail the rename
	// with a sharing violation, which no fs error matches, so every other
	// refusal counts as a folder in use: it stays in place all the same.
	if err != nil {
		return Aside{}, &InUseError{Path: version, Err: err}
	}

	return aside, nil
}

// Path returns the set-aside folder.
func (a Aside) Path() string {
	return a.path
}

// Remove deletes the set-aside folder the way Windows allows while a
// program may still use it: its .exe files first, then the rest, and
// reports whether the folder is gone. At the first .exe that Windows
// refuses to delete, because a process runs it, Remove stops and leaves the
// rest intact for that process. Windows also refuses to delete a DLL that a
// program loaded, like the php8ts.dll of a web server: what remains then
// stays too. Either way a later run removes the folder, so it is no error
// for the command, which did its work before: Options.Left hears why the
// folder stays.
func (a Aside) Remove() bool {
	if err := a.remove(); err != nil {
		a.left(a.path, err)

		return false
	}

	return true
}

// remove deletes the .exe files of the folder, then the rest. Its error
// says why the folder stays.
func (a Aside) remove() error {
	programs, err := findPrograms(a.path)
	if err != nil {
		return err
	}

	for _, program := range programs {
		if err := removeProgram(program); err != nil {
			return err
		}
	}

	return os.RemoveAll(a.path)
}

// findPrograms returns the .exe files below dir, whatever the case of
// their extension, like PHP.EXE.
func findPrograms(dir string) ([]string, error) {
	var programs []string

	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.Type().IsRegular() && strings.EqualFold(filepath.Ext(path), ".exe") {
			programs = append(programs, path)
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list the programs of %s: %w", dir, err)
	}

	return programs, nil
}

// removeProgram deletes the program at path, which may be gone already.
// Windows refuses to delete the program of a running process with access
// denied, and one that another process reads with a sharing violation:
// either way, the folder waits for a later run.
func removeProgram(path string) error {
	err := os.Remove(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}

// RetirePrevious renames each folder that an update set aside for minor,
// versions\.prev-<minor>-*, to versions\.old-<minor>-<random>, the name of a
// folder that a removal starts on. phpv uninstall calls it before it sets
// the version aside: a .prev- folder while versions\<minor> is missing is
// what Clean puts back, and after an uninstall none may come back. Clean
// then removes each one as it removes any .old- folder, now or after the
// program that runs from it ends. When Windows does not let phpv rename a
// folder, RetirePrevious stops with an *InUseError and the version stays
// installed.
func (h Home) RetirePrevious(minor string) error {
	if _, err := h.VersionPath(minor); err != nil {
		return err
	}

	entries, err := readLeftovers(h.VersionsDir())
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if of, ok := previousMinor(entry.Name()); !ok || of != minor {
			continue
		}

		from := filepath.Join(h.VersionsDir(), entry.Name())
		if err := platform.Rename(from, filepath.Join(h.VersionsDir(), oldPrefix+minor+"-"+rand.Text())); err != nil {
			return &InUseError{Path: from, Err: err}
		}
	}

	return nil
}
