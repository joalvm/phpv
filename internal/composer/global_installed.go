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
	"unicode"
)

// GlobalPackage is a global package of Composer with what Composer wrote of
// it when it installed it. Nothing of it is to be trusted: it holds no
// character that a terminal may not show.
type GlobalPackage struct {
	// Name is the name in composer.json, like laravel/installer.
	Name string

	// Version is the installed version, without the v before its first digit,
	// or "" when it is unknown.
	Version string

	// Description is what the package says of itself, in one line.
	Description string

	// Commands are the commands that the package adds, without folder or
	// extension, each one once.
	Commands []string

	// Installed reports a package that Composer installed, whatever it wrote
	// of it.
	Installed bool
}

// installedPackage is a package of the installed.json of Composer 2.
type installedPackage struct {
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Bin         []string `json:"bin"`
}

// GlobalInstalled returns a GlobalPackage for each name of GlobalPackages, in
// the same order, with what vendor\composer\installed.json says of it. A
// package that is not there, or no file at all, has its name only. A file that
// is not the one of Composer 2 is an error that names it, and the packages come
// with it, with their names only.
func (s *Service) GlobalInstalled() ([]GlobalPackage, error) {
	names, err := s.GlobalPackages()
	if err != nil {
		return nil, err
	}

	installed, err := s.installedPackages()
	packages := make([]GlobalPackage, len(names))

	for i, name := range names {
		entry, found := installed[strings.ToLower(name)]
		if found {
			packages[i] = described(name, entry)
		} else {
			packages[i] = GlobalPackage{Name: printable(name)}
		}
	}

	return packages, err
}

// installedGlobal returns the global package name with what installed.json says
// of it, or none when Composer did not install it.
func (s *Service) installedGlobal(name string) (GlobalPackage, error) {
	installed, err := s.installedPackages()
	if err != nil {
		return GlobalPackage{}, err
	}

	entry, found := installed[strings.ToLower(name)]
	if !found {
		return GlobalPackage{}, nil
	}

	return described(name, entry), nil
}

// installedPackages returns the packages that Composer installed in its global
// folder, by their names in lower case, and none when it wrote no file.
func (s *Service) installedPackages() (map[string]installedPackage, error) {
	file := filepath.Join(s.home.ComposerDir(), "vendor", "composer", "installed.json")

	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read what Composer installed in %s: %w", file, err)
	}

	installed, err := parseInstalled(data)
	if err != nil {
		return nil, &installedError{path: file, err: err}
	}

	return installed, nil
}

// parseInstalled returns the packages of the installed.json of Composer 2 in
// data, by their names in lower case, as Composer compares them.
func parseInstalled(data []byte) (map[string]installedPackage, error) {
	var document struct {
		Packages []installedPackage `json:"packages"`
	}

	if err := json.Unmarshal(data, &document); err != nil {
		return nil, err
	}

	if document.Packages == nil {
		return nil, errors.New("it holds no list of packages")
	}

	installed := make(map[string]installedPackage, len(document.Packages))
	for _, entry := range document.Packages {
		installed[strings.ToLower(entry.Name)] = entry
	}

	return installed, nil
}

// described returns the global package name with what entry says of it.
func described(name string, entry installedPackage) GlobalPackage {
	version := withoutV(entry.Version)
	if !isPrintable(version) {
		version = ""
	}

	return GlobalPackage{
		Name:        printable(name),
		Version:     version,
		Description: oneLine(entry.Description),
		Commands:    commandNames(entry.Bin),
		Installed:   true,
	}
}

// commandNames returns the name of each file of bin, without folder or
// extension, once each. A name that is not printable ASCII is left out.
func commandNames(bin []string) []string {
	var names []string

	for _, file := range bin {
		base := path.Base(strings.ReplaceAll(file, `\`, "/"))
		name := strings.TrimSuffix(base, path.Ext(base))

		if name != "" && name != "." && name != "/" && isPrintable(name) && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}

	return names
}

// printable returns text without the characters that the terminal may not
// show.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}

		return -1
	}, text)
}

// oneLine returns text as one line that a terminal may show: each run of
// spaces and line breaks is one space, and nothing else that it may not show
// stays.
func oneLine(text string) string {
	spaced := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}

		return r
	}, text)

	return strings.Join(strings.Fields(printable(spaced)), " ")
}
