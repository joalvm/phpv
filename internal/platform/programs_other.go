//go:build !windows

package platform

// fileNames returns the names that a shell tries for the program name: the
// name alone, since no extension makes a file a program.
func fileNames(name string, _ func(string) string) []string {
	return []string{name}
}

// ExpandFolder returns folder as it is: outside Windows, a PATH entry has
// no variables to expand.
func ExpandFolder(folder string, _ func(string) string) string {
	return folder
}

// foldCase returns name as it is: outside Windows, names differ by case.
func foldCase(name string) string {
	return name
}
