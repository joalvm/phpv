package home

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/joalvm/phpv/internal/platform"
)

// Installed returns the installed minor versions, sorted as numbers: the
// folders of versions whose names are minor versions and that hold a
// php.exe. A version folder without one is damaged (see Damaged). Staging
// and set-aside folders, files, links, and folders with other names are no
// version. A missing versions folder is no version and no error.
func (h Home) Installed() ([]string, error) {
	entries, err := os.ReadDir(h.VersionsDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("list the installed versions: %w", err)
	}

	var minors []string

	for _, entry := range entries {
		if !entry.IsDir() || ValidateMinor(entry.Name()) != nil {
			continue
		}

		if !hasProgram(filepath.Join(h.VersionsDir(), entry.Name())) {
			continue
		}

		minors = append(minors, entry.Name())
	}

	slices.SortFunc(minors, CompareMinor)

	return minors, nil
}

// Active returns the active minor version: the name of the folder that
// current points to. No current is no active version: "" and no error. A
// current that is not a junction returns the *platform.NotJunctionError,
// and a junction to anything but the folder of a minor version in versions
// returns a *TargetError.
func (h Home) Active() (string, error) {
	link := h.CurrentPath()

	target, err := platform.ReadJunction(link)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}

	if err != nil {
		return "", err
	}

	target = filepath.Clean(target)

	minor := filepath.Base(target)
	if ValidateMinor(minor) != nil || !sameFolder(filepath.Dir(target), h.VersionsDir()) {
		return "", &TargetError{Link: link, Target: target}
	}

	return minor, nil
}

// sameFolder reports whether a and b name the same folder: spelled alike,
// or both on disk as one folder, as when Windows spells the root in another
// case or with its short 8.3 names.
func sameFolder(a, b string) bool {
	return a == b || platform.SameFile(a, b)
}
