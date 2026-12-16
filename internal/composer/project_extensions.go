package composer

import (
	"cmp"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/phpexec"
)

// extensionPrefix starts the key of a requirement that is an extension.
const extensionPrefix = "ext-"

// extensionRequest is one extension that one asker asks for: composer.json,
// the name of a package, or composer.lock.
type extensionRequest struct {
	name string
	by   string
}

// projectExtensions returns the extensions that the project asks for: the
// ext-* keys of require and require-dev in manifest, of platform and
// platform-dev in lock, and of the require of each of packages. The prefix is
// read without case; php, lib-* and the names of packages are no extensions.
// A key whose name holds a character other than ASCII letters, digits, _, .
// and - is no extension either, and is skipped: a project is not trusted, and
// what it names reaches the terminal.
func projectExtensions(manifest, lock map[string]any, packages []lockPackage) []Extension {
	requests := slices.Concat(
		extensionRequests(section(manifest, "require"), manifestFile),
		extensionRequests(section(manifest, "require-dev"), manifestFile),
		extensionRequests(section(lock, "platform"), lockFile),
		extensionRequests(section(lock, "platform-dev"), lockFile),
	)

	for _, pkg := range packages {
		requests = append(requests, extensionRequests(pkg.require, cmp.Or(pkg.name, lockFile))...)
	}

	return groupExtensions(requests)
}

// extensionRequests returns what the extensions among the keys of
// requirements, which by asks for, are.
func extensionRequests(requirements map[string]any, by string) []extensionRequest {
	var requests []extensionRequest

	for key := range requirements {
		// The key is read as it is, not lowercased first: lowercasing turns
		// the Kelvin sign into a k, and a key of other characters into a name.
		if len(key) <= len(extensionPrefix) || !strings.EqualFold(key[:len(extensionPrefix)], extensionPrefix) {
			continue
		}

		if name := key[len(extensionPrefix):]; isName(name) {
			requests = append(requests, extensionRequest{name: phpexec.ExtensionName(name), by: by})
		}
	}

	return requests
}

// groupExtensions returns one Extension per name among requests, sorted by
// name, each with its askers once, in the order that Extension.RequiredBy
// says.
func groupExtensions(requests []extensionRequest) []Extension {
	slices.SortFunc(requests, func(a, b extensionRequest) int {
		return cmp.Or(cmp.Compare(a.name, b.name), cmp.Compare(askerRank(a.by), askerRank(b.by)), cmp.Compare(a.by, b.by))
	})

	var extensions []Extension

	for _, request := range slices.Compact(requests) {
		if last := len(extensions) - 1; last >= 0 && extensions[last].Name == request.name {
			extensions[last].RequiredBy = append(extensions[last].RequiredBy, request.by)

			continue
		}

		extensions = append(extensions, Extension{Name: request.name, RequiredBy: []string{request.by}})
	}

	return extensions
}

// askerRank orders the askers of an extension: composer.json, then the
// packages, then composer.lock.
func askerRank(by string) int {
	switch by {
	case manifestFile:
		return 0
	case lockFile:
		return 2
	default:
		return 1
	}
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
