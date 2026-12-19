package home

import (
	"cmp"
	"path/filepath"
	"regexp"
	"strings"
)

// minorPattern matches a minor version, like 8.5: two numbers joined by a
// dot, each without leading zeros, and nothing else. A value that passes
// can never name a path outside its folder.
var minorPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// VersionsDir returns the folder that holds one folder per installed minor
// version, with the staging and set-aside folders beside them.
func (h Home) VersionsDir() string {
	return filepath.Join(h.root, "versions")
}

// CurrentPath returns the path of current, the junction to the folder of
// the active version.
func (h Home) CurrentPath() string {
	return filepath.Join(h.root, "current")
}

// ConfigDir returns the folder of the layer files. It sits outside the
// versions folder, so update and uninstall never touch a layer.
func (h Home) ConfigDir() string {
	return filepath.Join(h.root, "config")
}

// GlobalLayerPath returns the path of the global layer.
func (h Home) GlobalLayerPath() string {
	return filepath.Join(h.ConfigDir(), "global.toml")
}

// BinDir returns the folder of composer.exe, and of phpv.exe when the
// install script put it there.
func (h Home) BinDir() string {
	return filepath.Join(h.root, "bin")
}

// LauncherPath returns the path of composer.exe, the copy of the phpv
// binary that starts Composer.
func (h Home) LauncherPath() string {
	return filepath.Join(h.BinDir(), "composer.exe")
}

// LauncherVersionPath returns the path of the file that holds the version
// of the phpv binary that composer.exe was copied from.
func (h Home) LauncherVersionPath() string {
	return filepath.Join(h.BinDir(), ".launcher-version")
}

// ComposerDir returns the folder of composer.phar.
func (h Home) ComposerDir() string {
	return filepath.Join(h.root, "composer")
}

// ComposerPharPath returns the path of composer.phar.
func (h Home) ComposerPharPath() string {
	return filepath.Join(h.ComposerDir(), "composer.phar")
}

// ComposerBinDir returns the folder where Composer puts the commands of
// the global packages. It may not exist: Composer creates it with the first
// package.
func (h Home) ComposerBinDir() string {
	return filepath.Join(h.ComposerDir(), "vendor", "bin")
}

// LockPath returns the path of the file that a command locks while it
// writes.
func (h Home) LockPath() string {
	return filepath.Join(h.root, ".lock")
}

// VersionPath returns the folder of a minor version, like 8.5.
func (h Home) VersionPath(minor string) (string, error) {
	if err := ValidateMinor(minor); err != nil {
		return "", err
	}

	return filepath.Join(h.VersionsDir(), minor), nil
}

// LayerPath returns the path of the layer file of a minor version, like 8.5.
func (h Home) LayerPath(minor string) (string, error) {
	if err := ValidateMinor(minor); err != nil {
		return "", err
	}

	return filepath.Join(h.ConfigDir(), minor+".toml"), nil
}

// ValidateMinor returns ErrEmptyVersion for an empty value, and a
// *VersionError for anything but a minor version, like 8.5. A command
// checks its argument with it before any work, with the same rule that
// every path of a version follows.
func ValidateMinor(minor string) error {
	if minor == "" {
		return ErrEmptyVersion
	}

	if !minorPattern.MatchString(minor) {
		return &VersionError{Value: minor}
	}

	return nil
}

// CompareMinor orders two minor versions as numbers, the way cmp.Compare
// orders numbers: 8.10 comes after 8.9. Two values that are not minor
// versions still compare in a fixed order, so a sort never breaks.
func CompareMinor(a, b string) int {
	aMajor, aMinor, _ := strings.Cut(a, ".")
	bMajor, bMinor, _ := strings.Cut(b, ".")

	return cmp.Or(compareNumbers(aMajor, bMajor), compareNumbers(aMinor, bMinor))
}

// compareNumbers compares two numbers written without leading zeros, of any
// length: the longer one is greater, and two of the same length compare as
// text.
func compareNumbers(a, b string) int {
	return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b))
}
