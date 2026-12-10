package home

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Clean removes what earlier runs left in versions: each set-aside folder,
// .old-*, the way Aside.Remove does, and each staging folder, zip or
// temporary download, .tmp-*. It returns the set-aside folders that a
// program still runs from, which a later run removes. Version folders and
// everything outside versions stay as they are, and a missing versions
// folder leaves nothing to clean.
func (h Home) Clean() ([]string, error) {
	entries, err := os.ReadDir(h.VersionsDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("list the leftovers of %s: %w", h.VersionsDir(), err)
	}

	var (
		inUse []string
		errs  []error
	)

	for _, entry := range entries {
		path := filepath.Join(h.VersionsDir(), entry.Name())

		used, err := removeLeftover(path, entry.Name())
		if err != nil {
			errs = append(errs, err)
		}

		if used {
			inUse = append(inUse, path)
		}
	}

	return inUse, errors.Join(errs...)
}

// removeLeftover removes path when its name marks what an earlier run
// left, and reports whether a program still runs from it.
func removeLeftover(path, name string) (bool, error) {
	switch {
	case strings.HasPrefix(name, ".tmp-"):
		return false, os.RemoveAll(path)
	case strings.HasPrefix(name, ".old-"):
		removed, err := Aside{path: path}.Remove()

		return !removed && err == nil, err
	default:
		return false, nil
	}
}
