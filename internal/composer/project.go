package composer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The files of a project that name the extensions it needs.
const (
	manifestFile = "composer.json"
	lockFile     = "composer.lock"
)

// extensionPrefix starts the key of a requirement that is an extension.
const extensionPrefix = "ext-"

// ProjectExtensions returns the extensions that the project in dir needs:
// the ext-* keys of require and require-dev in composer.json, and of
// platform, platform-dev and the require of each package of packages and
// packages-dev in composer.lock. One of the two files may be missing; with
// neither it returns an error that names dir, and a file that is not valid
// JSON, one that names the file. A name is the key without ext-, as
// ExtensionName reads it, sorted and without repeats. The prefix is read
// without case; php, lib-* and the names of packages are no extensions. A
// key whose name holds a character other than ASCII letters, digits, _, .
// and - is no extension either, and is skipped: a project is not trusted,
// and what it names reaches the terminal.
func ProjectExtensions(dir string) ([]string, error) {
	manifest, hasManifest, err := readProjectFile(dir, manifestFile)
	if err != nil {
		return nil, err
	}

	lock, hasLock, err := readProjectFile(dir, lockFile)
	if err != nil {
		return nil, err
	}

	if !hasManifest && !hasLock {
		return nil, &ProjectMissingError{dir: dir}
	}

	keys := slices.Concat(
		requirementKeys(manifest, "require", "require-dev"),
		requirementKeys(lock, "platform", "platform-dev"),
		packageKeys(lock, "packages", "packages-dev"),
	)

	return extensionNames(keys), nil
}

// ExtensionName returns name, the name of an extension as Composer names
// it, like the one that php -m prints or the key of a requirement without
// its ext-, as the name of its DLL: in lowercase, with spaces as -, and
// zend-opcache as opcache.
func ExtensionName(name string) string {
	name = strings.ReplaceAll(strings.ToLower(name), " ", "-")

	if name == "zend-opcache" {
		return "opcache"
	}

	return name
}

// readProjectFile returns the JSON object in the file name of dir, and
// whether the file is there. A file that is not JSON is a
// *projectInvalidError.
func readProjectFile(dir, name string) (map[string]any, bool, error) {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("read %s of the project: %w", name, err)
	}

	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		return nil, false, &projectInvalidError{file: name, err: err}
	}

	return document, true, nil
}

// requirementKeys returns the keys of each of sections in document, each
// of which is an object of requirements. A section that is missing, null or
// an empty array, as PHP writes an empty object, has none.
func requirementKeys(document map[string]any, sections ...string) []string {
	var keys []string

	for _, section := range sections {
		requirements, _ := document[section].(map[string]any)
		for key := range requirements {
			keys = append(keys, key)
		}
	}

	return keys
}

// packageKeys returns the keys of the require of each package in each of
// sections of document, which are arrays of packages.
func packageKeys(document map[string]any, sections ...string) []string {
	var keys []string

	for _, section := range sections {
		packages, _ := document[section].([]any)
		for _, item := range packages {
			pkg, _ := item.(map[string]any)
			keys = append(keys, requirementKeys(pkg, "require")...)
		}
	}

	return keys
}

// extensionNames returns the names of the extensions among keys, sorted
// and without repeats, and none, never nil, when no key is one.
func extensionNames(keys []string) []string {
	names := []string{}

	for _, key := range keys {
		// The key is read as it is, not lowercased first: lowercasing turns
		// the Kelvin sign into a k, and a key of other characters into a name.
		if len(key) <= len(extensionPrefix) || !strings.EqualFold(key[:len(extensionPrefix)], extensionPrefix) {
			continue
		}

		if name := key[len(extensionPrefix):]; isName(name) {
			names = append(names, ExtensionName(name))
		}
	}

	slices.Sort(names)

	return slices.Compact(names)
}

// isName reports whether name holds only ASCII letters, digits, _, . and -,
// the characters that the name of an extension may have.
func isName(name string) bool {
	for i := range len(name) {
		if c := name[i]; !isAlphanumeric(c) && strings.IndexByte("_.-", c) < 0 {
			return false
		}
	}

	return true
}

// isAlphanumeric reports whether c is an ASCII letter or digit.
func isAlphanumeric(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	default:
		return false
	}
}
