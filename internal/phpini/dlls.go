package phpini

import (
	"errors"
	"fmt"
	"io/fs"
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

		kind, ok, err := readKind(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("list the extensions in %s: %w", dir, err)
		}

		if ok {
			dlls[name] = kind
		}
	}

	return dlls, nil
}

// HasExtensionDLL reports whether the ext folder extDir holds the DLL of
// the extension called name, in lowercase, as phpv sync finds it: a
// php_<name>.dll that exports what PHP looks for. A folder that does not
// exist has none, and neither does a file that is no PE file, which PHP
// cannot load as an extension either. A DLL whose exports cannot be read is
// an error.
func HasExtensionDLL(extDir, name string) (bool, error) {
	entries, err := os.ReadDir(extDir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("list the extensions in %s: %w", extDir, err)
	}

	for _, entry := range entries {
		if found, ok := extensionName(entry.Name()); !ok || found != name || entry.IsDir() {
			continue
		}

		_, ok, err := readKind(filepath.Join(extDir, entry.Name()))
		if err != nil {
			return false, fmt.Errorf("read the extension %s in %s: %w", name, extDir, err)
		}

		return ok, nil
	}

	return false, nil
}

// readKind returns how php.ini loads the DLL at path, and whether it is an
// extension at all. A file that is no PE file exports nothing, so it is none.
func readKind(path string) (extensionKind, bool, error) {
	exports, err := platform.ReadExports(path)
	if errors.Is(err, platform.ErrNotPE) {
		return "", false, nil
	}

	if err != nil {
		return "", false, err
	}

	kind, ok := kindOf(exports)

	return kind, ok, nil
}

// extensionName returns the name of the extension that a file called
// php_<name>.dll holds, in lowercase, and whether the file is called so, in
// any case, as Windows finds it.
func extensionName(file string) (string, bool) {
	name, ok := strings.CutPrefix(strings.ToLower(file), "php_")
	if !ok {
		return "", false
	}

	name, ok = strings.CutSuffix(name, ".dll")

	return name, ok && name != ""
}

// ExtensionOf returns the extension that a library names, as a php.ini
// writes the value of an extension line, and as PHP prints it in a line that
// says it could not load it: the name of the extension, like gd, or the name
// of its DLL, php_gd.dll or php_gd, in any case. It returns the name in
// lowercase. A library that is none of them comes back in lowercase as it is:
// a path, or gd.dll, which PHP looks for as gd.dll and php_gd.dll.dll. Checked
// with PHP 8.5.13 on 2026-12-15.
func ExtensionOf(library string) string {
	library = strings.ToLower(library)

	name, ok := strings.CutPrefix(library, "php_")
	if name = strings.TrimSuffix(name, ".dll"); !ok || name == "" {
		return library
	}

	return name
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
