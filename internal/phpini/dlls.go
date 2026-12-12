package phpini

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/platform"
)

// extensionKind is how php.ini loads an extension: the directive that
// names it.
type extensionKind string

const (
	// normalExtension is loaded with extension=, like gd.
	normalExtension extensionKind = "extension"
	// zendExtension is loaded with zend_extension=, like opcache or xdebug.
	zendExtension extensionKind = "zend_extension"
)

// The exports that make a DLL an extension. PHP looks a Zend extension up
// by zend_extension_entry and a normal one by get_module.
const (
	zendExport   = "zend_extension_entry"
	moduleExport = "get_module"
)

// readDLLs returns the extensions of the ext folder dir, by name, each
// with how php.ini loads it. An extension is a php_<name>.dll file, like
// php_gd.dll for gd, that exports what PHP looks for.
func readDLLs(dir string) (map[string]extensionKind, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("list the extensions in %s: %w", dir, err)
	}

	dlls := map[string]extensionKind{}

	for _, entry := range entries {
		name, ok := extensionName(entry.Name())
		if !ok || entry.IsDir() {
			continue
		}

		exports, err := platform.ReadExports(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("list the extensions in %s: %w", dir, err)
		}

		if kind, ok := kindOf(exports); ok {
			dlls[name] = kind
		}
	}

	return dlls, nil
}

// extensionName returns the name of the extension that a file called
// php_<name>.dll holds, and whether the file is called so.
func extensionName(file string) (string, bool) {
	name, ok := strings.CutPrefix(file, "php_")
	if !ok {
		return "", false
	}

	name, ok = strings.CutSuffix(name, ".dll")

	return name, ok && name != ""
}

// dllFileName returns the file name of the DLL of the extension called name,
// php_<name>.dll: the reverse of extensionName.
func dllFileName(name string) string {
	return "php_" + name + ".dll"
}

// kindOf returns how php.ini loads a DLL with these exports, and whether
// the DLL is an extension at all. A DLL that exports both, like Xdebug, is
// a Zend extension: loaded with extension=, it refuses to start.
func kindOf(exports []string) (extensionKind, bool) {
	switch {
	case slices.Contains(exports, zendExport):
		return zendExtension, true
	case slices.Contains(exports, moduleExport):
		return normalExtension, true
	default:
		return "", false
	}
}
