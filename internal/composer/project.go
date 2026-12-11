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
// without case; php, lib-* and the names of packages are no extensions.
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
		name, isExtension := strings.CutPrefix(strings.ToLower(key), extensionPrefix)
		if isExtension && name != "" {
			names = append(names, ExtensionName(name))
		}
	}

	slices.Sort(names)

	return slices.Compact(names)
}
