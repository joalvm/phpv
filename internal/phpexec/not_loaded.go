package phpexec

import "strings"

// The words that PHP prints before the library that it could not load, with
// the quote that opens it: ext/standard/dl.c for an extension, and
// main/php_ini.c for a Zend extension.
const (
	dynamicLibraryWords = "Unable to load dynamic library '"
	zendExtensionWords  = "Failed loading Zend extension '"
)

// NotLoaded returns the library that a startup line says PHP could not
// load, as the php.ini names it: the text between the first pair of single
// quotes after "Unable to load dynamic library" or "Failed loading Zend
// extension". ok is false for any other line, and for one with no library
// between its quotes.
func NotLoaded(line string) (library string, ok bool) {
	for _, prefix := range []string{dynamicLibraryWords, zendExtensionWords} {
		_, after, found := strings.Cut(line, prefix)
		if !found {
			continue
		}

		library, _, closed := strings.Cut(after, "'")
		if !closed || library == "" {
			return "", false
		}

		return library, true
	}

	return "", false
}
