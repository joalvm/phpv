package composer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// GlobalPackages returns the names of the global packages of Composer: the
// keys of the object require of the composer.json in the folder of Composer
// that hold a slash, in their order in the file. require-dev and the names
// of the platform, like php, ext-gd or composer-plugin-api, are not
// packages. A composer.json that is missing, that is not JSON, or whose
// require is missing or is no object, has none: the list is empty, not nil.
// A file that cannot be read for another reason is an error that names its
// path.
func (s *Service) GlobalPackages() ([]string, error) {
	path := filepath.Join(s.home.ComposerDir(), manifestFile)

	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return []string{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read the global packages of Composer in %s: %w", path, err)
	}

	return requiredPackages(data), nil
}

// requiredPackages returns the package names in the last require of a
// composer.json, in the order of the file and without repeats, as the
// array that PHP builds from the object keeps them. It reads the tokens of
// the document, because a map would lose the order of the keys.
func requiredPackages(data []byte) []string {
	names := []string{}

	if !json.Valid(data) {
		return names
	}

	decoder := json.NewDecoder(bytes.NewReader(data))

	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return names
	}

	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return []string{}
		}

		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return []string{}
		}

		if key == "require" {
			names = objectPackages(value)
		}
	}

	return names
}

// objectPackages returns the keys of the JSON object in value that hold a
// slash, in their order and without repeats. A value that is no object has
// none.
func objectPackages(value json.RawMessage) []string {
	names := []string{}
	decoder := json.NewDecoder(bytes.NewReader(value))

	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return names
	}

	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return []string{}
		}

		var skipped json.RawMessage
		if err := decoder.Decode(&skipped); err != nil {
			return []string{}
		}

		name, isName := token.(string)
		if isName && strings.Contains(name, "/") && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}

	return names
}
