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
	rank askerRank
}

// askerRank orders the askers of an extension.
type askerRank int

// The ranks, in their order: composer.json, a package that it requires, a
// package that came with another one, and composer.lock.
const (
	askerManifest askerRank = iota
	askerDirect
	askerIndirect
	askerLock
)

// projectExtensions returns the extensions that the project asks for: the
// ext-* keys of require and require-dev in manifest, of platform and
// platform-dev in lock, and of the require of each of packages. The prefix is
// read without case; php, lib-* and the names of packages are no extensions.
// A key whose name holds a character other than ASCII letters, digits, _, .
// and - is no extension either, and is skipped: a project is not trusted, and
// what it names reaches the terminal.
func projectExtensions(manifest, lock map[string]any, packages []lockPackage) []Extension {
	requests := slices.Concat(
		extensionRequests(section(manifest, "require"), manifestFile, askerManifest),
		extensionRequests(section(manifest, "require-dev"), manifestFile, askerManifest),
		extensionRequests(section(lock, "platform"), lockFile, askerLock),
		extensionRequests(section(lock, "platform-dev"), lockFile, askerLock),
	)

	direct := directPackages(manifest)

	for _, pkg := range packages {
		rank := askerIndirect

		switch {
		case pkg.name == "":
			rank = askerLock
		case direct[pkg.name]:
			rank = askerDirect
		}

		requests = append(requests, extensionRequests(pkg.require, cmp.Or(pkg.name, lockFile), rank)...)
	}

	return groupExtensions(requests)
}

// directPackages returns the names that require and require-dev of manifest
// hold, in lowercase, as composer.lock writes the name of a package.
func directPackages(manifest map[string]any) map[string]bool {
	names := map[string]bool{}

	for _, key := range []string{"require", "require-dev"} {
		for name := range section(manifest, key) {
			names[strings.ToLower(name)] = true
		}
	}

	return names
}

// extensionRequests returns what the extensions among the keys of
// requirements, which by asks for, are. rank is the place of by among the
// askers.
func extensionRequests(requirements map[string]any, by string, rank askerRank) []extensionRequest {
	var requests []extensionRequest

	for key := range requirements {
		// The key is read as it is, not lowercased first: lowercasing turns
		// the Kelvin sign into a k, and a key of other characters into a name.
		if len(key) <= len(extensionPrefix) || !strings.EqualFold(key[:len(extensionPrefix)], extensionPrefix) {
			continue
		}

		if name := key[len(extensionPrefix):]; isName(name) {
			requests = append(requests, extensionRequest{name: phpexec.ExtensionName(name), by: by, rank: rank})
		}
	}

	return requests
}

// groupExtensions returns one Extension per name among requests, sorted by
// name, each with its askers once, in the order that Extension.RequiredBy
// says.
func groupExtensions(requests []extensionRequest) []Extension {
	slices.SortFunc(requests, func(a, b extensionRequest) int {
		return cmp.Or(cmp.Compare(a.name, b.name), cmp.Compare(a.rank, b.rank), cmp.Compare(a.by, b.by))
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
