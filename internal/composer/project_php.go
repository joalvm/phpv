package composer

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/phpbuild"
)

// lockPackage is a package of composer.lock.
type lockPackage struct {
	// name is its name when Composer allows it, and empty otherwise.
	name string

	require  map[string]any
	conflict map[string]any

	// provide and replace hold what the package stands for, like the ext-ctype
	// of a polyfill.
	provide map[string]any
	replace map[string]any
}

// lockPackages returns the packages of lock, those of packages first and
// then those of packages-dev. An item that is no object has no name and no
// requirements.
func lockPackages(lock map[string]any) []lockPackage {
	var packages []lockPackage

	for _, key := range []string{"packages", "packages-dev"} {
		items, _ := lock[key].([]any)

		for _, item := range items {
			document, _ := item.(map[string]any)

			pkg := packageOf(document)
			if name, _ := document["name"].(string); packageName.MatchString(name) {
				pkg.name = name
			}

			packages = append(packages, pkg)
		}
	}

	return packages
}

// packageOf returns what document, a package of composer.lock or a
// composer.json, says of a package, without its name.
func packageOf(document map[string]any) lockPackage {
	return lockPackage{
		require:  section(document, "require"),
		conflict: section(document, "conflict"),
		provide:  section(document, "provide"),
		replace:  section(document, "replace"),
	}
}

// packagesPHP returns the constraints of PHP of the packages with a name,
// sorted by the name of the package: for each, what it asks for, and then what
// it conflicts with.
func packagesPHP(packages []lockPackage) []PHPRequirement {
	var requirements []PHPRequirement

	for _, pkg := range packages {
		if pkg.name == "" {
			continue
		}

		for _, constraint := range phpConstraints(pkg.require) {
			requirements = append(requirements, PHPRequirement{Package: pkg.name, Constraint: constraint})
		}

		for _, constraint := range phpConstraints(pkg.conflict) {
			requirements = append(requirements, PHPRequirement{Package: pkg.name, Constraint: constraint, Conflict: true})
		}
	}

	slices.SortStableFunc(requirements, func(a, b PHPRequirement) int {
		return cmp.Compare(a.Package, b.Package)
	})

	return requirements
}

// phpConstraints returns the constraints that requirements holds for php and
// then for php-64bit, which counts as php: a version must meet both. Every
// other php-* key is skipped. A value that is no text, or has a character
// outside printable ASCII, is skipped too. Composer lowercases the key of a
// requirement, so PHP is php. It keeps the last of two keys that differ only
// in case, and phpv, which reads an object without its order, keeps both.
func phpConstraints(requirements map[string]any) []string {
	var constraints []string

	for _, key := range []string{"php", "php-64bit"} {
		for _, value := range valuesOf(requirements, key) {
			if text, ok := value.(string); ok && isPrintable(text) {
				constraints = append(constraints, text)
			}
		}
	}

	return constraints
}

// platformVersion returns the version of config.platform.php of manifest, of
// one to three numbers where a missing one is 0, and nil for any other value.
func platformVersion(manifest map[string]any) *phpbuild.Version {
	platform := section(section(manifest, "config"), "platform")

	for _, value := range valuesOf(platform, "php") {
		text, ok := value.(string)
		if !ok {
			continue
		}

		if version, ok := parsePlatform(text); ok {
			return &version
		}
	}

	return nil
}

// parsePlatform reads text as a version of one to three numbers.
func parsePlatform(text string) (phpbuild.Version, bool) {
	parts := strings.Split(text, ".")
	if len(parts) > 3 {
		return phpbuild.Version{}, false
	}

	for len(parts) < 3 {
		parts = append(parts, "0")
	}

	version, err := phpbuild.ParseVersion(strings.Join(parts, "."))

	return version, err == nil
}

// valuesOf returns the values of the keys of object that are name without
// case, sorted by key so that the same file gives the same answer.
func valuesOf(object map[string]any, name string) []any {
	var values []any

	for _, key := range slices.Sorted(maps.Keys(object)) {
		if strings.EqualFold(key, name) {
			values = append(values, object[key])
		}
	}

	return values
}

// isPrintable reports whether text holds only printable ASCII: no control
// character, no escape sequence and no letter outside ASCII.
func isPrintable(text string) bool {
	for i := range len(text) {
		if c := text[i]; c < ' ' || c > '~' {
			return false
		}
	}

	return true
}
