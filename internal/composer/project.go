package composer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/joalvm/phpv/internal/phpbuild"
)

// The files of a project that say what it asks for.
const (
	manifestFile = "composer.json"
	lockFile     = "composer.lock"
)

// packageName is the pattern that the schema of Composer gives to the name
// of a project and of a package. Go's $ matches only at the end of the text,
// where PHP's also matches before a last line break.
var packageName = regexp.MustCompile(`^[a-z0-9]([_.-]?[a-z0-9]+)*/[a-z0-9](([_.]|-{1,2})?[a-z0-9]+)*$`)

// Project is what the Composer project of a folder asks for. A project is
// not trusted: a package name, an extension name or a constraint with a
// character that the terminal may not show is left out.
type Project struct {
	// Name is the name in composer.json when Composer allows it, and the
	// name of the folder otherwise.
	Name string

	// PHP holds the constraints of PHP of the project itself, as text: the
	// one of php, then the one of php-64bit. It is empty when the project
	// says nothing about PHP, and its first element is the one to show.
	PHP []string

	// Packages holds the constraints of PHP of the packages in composer.lock,
	// sorted by the name of the package, and the PHP that the project itself
	// conflicts with, under its name. A package whose name Composer does not
	// allow has none.
	Packages []PHPRequirement

	// Platform is the version of PHP that the simulated platform sets, and nil
	// when it sets none that is a version.
	Platform *phpbuild.Version

	// Requirements holds everything that the project asks of the platform,
	// sorted by package, and then by who asks.
	Requirements []Requirement

	// Simulated holds what the platform that composer install simulates changes,
	// by the name of the package.
	Simulated map[string]Simulated

	// Extensions holds the extensions that the project asks for, sorted by
	// name.
	Extensions []Extension

	// provides holds what the project and its packages provide or replace for
	// each package of the platform, as text.
	provides map[string][]string
}

// PHPRequirement is a constraint of PHP, as text, that a package has.
type PHPRequirement struct {
	Package    string
	Constraint string

	// Conflict says that the package refuses every PHP that meets the
	// constraint, and otherwise every PHP that does not.
	Conflict bool
}

// Extension is an extension that a project asks for and who asks for it.
type Extension struct {
	// Name is the name of its DLL, as ExtensionName reads it.
	Name string

	// RequiredBy holds composer.json when it asks for the extension, then
	// the packages that ask for it, the ones that composer.json requires
	// before the ones that came with them, each sorted by name, then
	// composer.lock when its platform or a package whose name Composer does
	// not allow asks.
	RequiredBy []string

	// Provided says that Composer accepts the project without the extension: a
	// package provides or replaces it, as a polyfill does, or config.platform
	// sets it.
	Provided bool
}

// ReadProject returns what the project in dir asks for, from composer.json
// and composer.lock. dir is the absolute path of the folder of the project,
// whose last element names a project that has no name of its own.
// composerDir is the folder of Composer, whose config.json simulates the
// platform of a project that says nothing of it; empty, or with no config.json
// that phpv can read, it simulates nothing. One of
// the two files of the project may be missing; with neither it returns a
// *ProjectMissingError that names dir, and a file that is not valid JSON, an
// error that names the file.
func ReadProject(dir, composerDir string) (Project, error) {
	manifest, hasManifest, err := readProjectFile(dir, manifestFile)
	if err != nil {
		return Project{}, err
	}

	lock, hasLock, err := readProjectFile(dir, lockFile)
	if err != nil {
		return Project{}, err
	}

	if !hasManifest && !hasLock {
		return Project{}, &ProjectMissingError{dir: dir}
	}

	packages := lockPackages(lock)

	project := packageOf(manifest)
	project.name = projectName(manifest, dir)

	// The PHP of the project itself is in the require and require-dev of
	// composer.json, or, with no composer.json, in the platform of
	// composer.lock.
	required, requiredDev := section(lock, "platform"), section(lock, "platform-dev")
	if hasManifest {
		required, requiredDev = section(manifest, "require"), section(manifest, "require-dev")
	}

	simulated := simulatedPlatform(manifest, lock, composerDir)

	return Project{
		Name:         project.name,
		PHP:          append(phpConstraints(required), phpConstraints(requiredDev)...),
		Packages:     packagesPHP(append(packages, lockPackage{name: project.name, conflict: project.conflict})),
		Platform:     platformVersion(simulated),
		Requirements: projectRequirements(manifest, lock, packages),
		Simulated:    simulated,
		Extensions:   projectExtensions(manifest, lock, packages),
		provides:     provisions(append(packages, project)),
	}, nil
}

// ExtensionNames returns the names of the extensions of p, sorted and
// without repeats, and none, never nil, when it asks for none.
func (p Project) ExtensionNames() []string {
	names := make([]string, 0, len(p.Extensions))

	for _, extension := range p.Extensions {
		names = append(names, extension.Name)
	}

	return names
}

// projectName returns the name of composer.json when Composer allows it, and
// the name of the folder otherwise, without the characters that the terminal
// may not show: a folder may be named with any of them.
func projectName(manifest map[string]any, dir string) string {
	if name, ok := manifest["name"].(string); ok && packageName.MatchString(name) {
		return name
	}

	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}

		return -1
	}, filepath.Base(dir))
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

// section returns the object that document holds under key. A section that
// is missing, null, an empty array, as PHP writes an empty object, or any
// other value, has none, and so is nil.
func section(document map[string]any, key string) map[string]any {
	object, _ := document[key].(map[string]any)

	return object
}

// HasProject reports whether dir holds a composer.json or a composer.lock, the
// files that make a folder a project, whatever they hold: a file that cannot be
// read is a project whose error the user comes to see.
func HasProject(dir string) bool {
	for _, name := range []string{manifestFile, lockFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}

	return false
}
