package selfupdate

import (
	"os"
	"path/filepath"
	"strings"
)

// installedByScoop reports whether Scoop installed the phpv at exe: the
// program sits below a folder apps\phpv whose parent also holds a folder
// shims. That is true of every Scoop root, the default one, a custom SCOOP
// folder and the global one, whose apps folder is the parent of every app
// and sits beside the shims folder that holds their shortcuts. The names
// compare without case, whatever the file system does.
func installedByScoop(exe string) bool {
	for dir := filepath.Dir(exe); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		apps := filepath.Dir(dir)

		if hasName(dir, "phpv") && hasName(apps, "apps") && holdsShims(filepath.Dir(apps)) {
			return true
		}
	}

	return false
}

// hasName reports whether the last element of path is name, in any case.
func hasName(path, name string) bool {
	return strings.EqualFold(filepath.Base(path), name)
}

// holdsShims reports whether dir holds a folder named shims, in any case.
func holdsShims(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}

	for _, entry := range entries {
		if entry.IsDir() && strings.EqualFold(entry.Name(), "shims") {
			return true
		}
	}

	return false
}
