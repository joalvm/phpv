package platform

import (
	"os"
	"path/filepath"
)

// FindPrograms returns the path of every file that the PATH of getenv
// finds for the program name, in the order a shell tries them: folder by
// folder, and in each folder the names that fileNames gives, which on
// Windows are name with each extension of PATHEXT in its order. A folder
// listed twice, as the user PATH compares folders, is searched once, and a
// folder that does not exist has no program. An entry is searched as it is
// written: no shell expands a %VARIABLE% of the PATH that it gets, so an
// entry that holds one finds nothing. Each path spells the file as its
// folder does. The search reads folders and never runs a program.
func FindPrograms(name string, getenv func(string) string) []string {
	var (
		found []string
		seen  = map[string]bool{}
	)

	for _, folder := range filepath.SplitList(getenv("PATH")) {
		if folder == "" {
			continue
		}

		id := foldCase(filepath.Clean(folder))
		if seen[id] {
			continue
		}

		seen[id] = true

		found = append(found, programsIn(folder, fileNames(name, getenv))...)
	}

	return found
}

// programsIn returns the path of each file of folder that one of names
// spells, in the order of names. A name matches a file the way the system
// compares names, and a folder with that name is no program.
func programsIn(folder string, names []string) []string {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil
	}

	spelled := make(map[string]string, len(entries))
	for _, entry := range entries {
		spelled[foldCase(entry.Name())] = entry.Name()
	}

	var found []string

	for _, name := range names {
		actual, ok := spelled[foldCase(name)]
		if !ok {
			continue
		}

		path := filepath.Join(folder, actual)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			found = append(found, path)
		}
	}

	return found
}
