package platform

import (
	"regexp"
	"strings"
)

// defaultExtensions is what Windows tries, in this order, when PATHEXT
// is not set.
const defaultExtensions = ".COM;.EXE;.BAT;.CMD"

// variablePattern matches a %VARIABLE% of a PATH entry.
var variablePattern = regexp.MustCompile(`%([^%;]+)%`)

// fileNames returns the names that a shell tries for the program name: name
// with each extension of PATHEXT, in its order. An empty entry, or one that
// does not start with a dot, is no extension.
func fileNames(name string, getenv func(string) string) []string {
	extensions := getenv("PATHEXT")
	if extensions == "" {
		extensions = defaultExtensions
	}

	var names []string

	for extension := range strings.SplitSeq(extensions, ";") {
		if strings.HasPrefix(extension, ".") {
			names = append(names, name+extension)
		}
	}

	return names
}

// ExpandFolder expands the %VARIABLES% of a PATH entry with getenv, as the
// user PATH expands them to compare its entries. A variable that getenv
// does not know stays as it is written.
func ExpandFolder(folder string, getenv func(string) string) string {
	return variablePattern.ReplaceAllStringFunc(folder, func(variable string) string {
		if value := getenv(strings.Trim(variable, "%")); value != "" {
			return value
		}

		return variable
	})
}

// foldCase makes two names that Windows compares as equal the same text.
func foldCase(name string) string {
	return strings.ToLower(name)
}
