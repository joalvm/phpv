package composer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// onDiskPackage is what installed.json holds of a global package. Nothing of
// it is trusted: a text that is not printable ASCII is left out.
type onDiskPackage struct {
	// version is the installed version, without the v that goes before a
	// digit, or "".
	version string

	// commands are the names of its commands, without folder or extension.
	commands []string
}

// onDisk returns what installed.json holds of the global package name, and
// nothing without the file or without the package. A file that is not of
// Composer is an error that names it.
func (s *Service) onDisk(name string) (onDiskPackage, error) {
	file := filepath.Join(s.home.ComposerDir(), "vendor", "composer", "installed.json")

	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return onDiskPackage{}, nil
	}

	if err != nil {
		return onDiskPackage{}, fmt.Errorf("read the installed global packages in %s: %w", file, err)
	}

	found, err := readOnDisk(data, name)
	if err != nil {
		return onDiskPackage{}, fmt.Errorf("read the installed global packages in %s: %w", file, err)
	}

	return found, nil
}

// readOnDisk returns what the installed.json in data holds of the package
// name, without case.
func readOnDisk(data []byte, name string) (onDiskPackage, error) {
	var installed struct {
		Packages []struct {
			Name    string   `json:"name"`
			Version string   `json:"version"`
			Bin     []string `json:"bin"`
		} `json:"packages"`
	}

	if err := json.Unmarshal(data, &installed); err != nil {
		return onDiskPackage{}, fmt.Errorf("it is no list of packages of Composer: %w", err)
	}

	if installed.Packages == nil {
		return onDiskPackage{}, errors.New("it holds no list of packages")
	}

	for _, entry := range installed.Packages {
		if !strings.EqualFold(entry.Name, name) {
			continue
		}

		found := onDiskPackage{commands: commandNames(entry.Bin)}
		if isPrintable(entry.Version) {
			found.version = withoutV(entry.Version)
		}

		return found, nil
	}

	return onDiskPackage{}, nil
}

// commandNames returns the name of each file of bin, without folder or
// extension and without repeats.
func commandNames(bin []string) []string {
	var names []string

	for _, file := range bin {
		base := path.Base(strings.ReplaceAll(file, `\`, "/"))
		name := strings.TrimSuffix(base, path.Ext(base))

		if name == "" || name == "." || name == "/" || !isPrintable(name) || slices.Contains(names, name) {
			continue
		}

		names = append(names, name)
	}

	return names
}
