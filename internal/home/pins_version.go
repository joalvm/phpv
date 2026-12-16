package home

import (
	"path/filepath"
	"strings"
)

// PinsVersion reports whether php, a program that the PATH finds, is the
// php.exe of an installed version that the PATH reaches through the folder of
// that version, and not through current: a terminal keeps running it whatever
// version phpv use makes the active one. The folder of a version is named for
// its minor version and sits below versions, which is told by the file, so a
// spelling of its parents does not hide it; current is named current, under
// any spelling of its parents.
func (h Home) PinsVersion(php string) bool {
	folder := filepath.Dir(php)

	return strings.EqualFold(filepath.Base(php), "php.exe") &&
		ValidateMinor(filepath.Base(folder)) == nil &&
		sameFolder(filepath.Dir(folder), h.VersionsDir())
}
