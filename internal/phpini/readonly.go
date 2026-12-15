package phpini

import (
	"slices"

	"github.com/joalvm/phpv/internal/home"
)

// checkReadOnly returns the *home.ReadOnlyError of the first file that a
// change would replace and that is read-only: the layer files, in the order
// given, and then the php.ini of each of versions, in theirs (Writing safely,
// step 3). A read-only file is no busy file, so phpv stops before it writes
// anything, and Force does not pass it.
func checkReadOnly(layers []string, versions []build) error {
	files := slices.Clone(layers)
	for _, v := range versions {
		files = append(files, v.iniPath())
	}

	for _, path := range files {
		if home.IsReadOnly(path) {
			return &home.ReadOnlyError{Path: path}
		}
	}

	return nil
}

// changedPaths returns the layer files that the edits change, which is what
// writing the layers replaces.
func (e editedLayers) changedPaths() []string {
	var paths []string

	for _, layer := range e {
		if layer.changed() {
			paths = append(paths, layer.path)
		}
	}

	return paths
}
