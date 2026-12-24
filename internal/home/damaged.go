package home

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

// DamagedVersion is a minor version that phpv holds and that cannot run: its
// php.exe is missing.
type DamagedVersion struct {
	// Minor is the minor version, like 8.5.
	Minor string
	// Path is where what the version had is: its folder, or, when the folder
	// is missing, the .prev- folder that Clean would put back.
	Path string
}

// DamagedError reports a command that asked for a damaged version.
type DamagedError struct {
	// Minor is the minor version, like 8.5.
	Minor string
}

// Error names the version.
func (e *DamagedError) Error() string {
	return fmt.Sprintf("PHP %s has no php.exe", e.Minor)
}

// Damaged returns the damaged versions, sorted as numbers: the version
// folders without a php.exe, and the versions without a folder that an
// interrupted update left in a .prev- folder with a php.exe. A link named
// like a version is neither. A missing versions folder is no version and no
// error. It changes nothing on disk.
func (h Home) Damaged() ([]DamagedVersion, error) {
	entries, err := readLeftovers(h.VersionsDir())
	if err != nil {
		return nil, err
	}

	paths := map[string]string{}
	present := map[string]bool{}

	for _, entry := range entries {
		name := entry.Name()
		present[name] = true

		if !entry.IsDir() || ValidateMinor(name) != nil {
			continue
		}

		if path := filepath.Join(h.VersionsDir(), name); !hasProgram(path) {
			paths[name] = path
		}
	}

	for minor, folders := range h.previousFolders(entries) {
		if !present[minor] {
			paths[minor] = h.highestPatch(folders)
		}
	}

	var damaged []DamagedVersion

	for _, minor := range slices.SortedFunc(maps.Keys(paths), CompareMinor) {
		damaged = append(damaged, DamagedVersion{Minor: minor, Path: paths[minor]})
	}

	return damaged, nil
}

// CheckDamaged returns a *DamagedError when minor, like 8.5, is damaged,
// for a command that was asked for that version. A version that is installed
// or that phpv does not hold is no error.
func (h Home) CheckDamaged(minor string) error {
	damaged, err := h.Damaged()
	if err != nil {
		return err
	}

	if slices.ContainsFunc(damaged, func(v DamagedVersion) bool { return v.Minor == minor }) {
		return &DamagedError{Minor: minor}
	}

	return nil
}

// hasProgram reports whether the folder dir holds a php.exe that is a file,
// also through a link. A php.exe that Windows does not let phpv look at
// counts as there: its error comes out when a command uses it.
func hasProgram(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "php.exe"))
	if err != nil {
		return !errors.Is(err, fs.ErrNotExist)
	}

	return info.Mode().IsRegular()
}
