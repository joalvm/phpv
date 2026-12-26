package composer

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// configFile is the file of the folder of Composer that sets it up for every
// project.
const configFile = "config.json"

// The files that simulate a package, as Simulated.By names them.
const (
	SimulatedByManifest = manifestFile
	SimulatedByConfig   = configFile
	SimulatedByLock     = lockFile
)

// Requirement is what a project asks of one package of the platform, like
// ext-gd ^8.0 or php >=8.1.
type Requirement struct {
	// Package is the name of the package, in lowercase, as Composer names it.
	Package string

	// Constraint is the constraint on its version, as text.
	Constraint string

	// Conflict says that the project refuses the versions that meet the
	// constraint, and otherwise asks for one of them.
	Conflict bool

	// RequiredBy holds who asks, in the order of Extension.RequiredBy.
	RequiredBy []string
}

// Simulated is what the platform that composer install simulates says of one
// package.
type Simulated struct {
	// Version is the version that Composer takes the package to have, as text.
	Version string

	// Hidden says that Composer takes the package not to be there.
	Hidden bool

	// By is the file that says it: SimulatedByManifest, SimulatedByConfig, or
	// SimulatedByLock when composer.lock keeps what neither of the others says
	// any more.
	By string
}

// platformRequest is one requirement that one asker asks for.
type platformRequest struct {
	name       string
	constraint string
	conflict   bool
	by         string
	rank       askerRank
}

// projectRequirements returns what the project asks of the platform: the
// require and require-dev of manifest, the platform and platform-dev of lock,
// the require and conflict of each of packages, and the conflict of manifest.
func projectRequirements(manifest, lock map[string]any, packages []lockPackage) []Requirement {
	own := slices.Concat(
		platformRequests(section(manifest, "require"), manifestFile, askerManifest),
		platformRequests(section(manifest, "require-dev"), manifestFile, askerManifest),
	)

	requests := slices.Concat(
		own,
		lockRequests(lock, own),
		conflicts(platformRequests(section(manifest, "conflict"), manifestFile, askerManifest)),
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

		by := cmp.Or(pkg.name, lockFile)
		requests = append(requests, platformRequests(pkg.require, by, rank)...)
		requests = append(requests, conflicts(platformRequests(pkg.conflict, by, rank))...)
	}

	return groupRequirements(requests)
}

// lockRequests returns what the platform and platform-dev of lock ask for, but
// the packages that composer.json asks for already, as own says.
func lockRequests(lock map[string]any, own []platformRequest) []platformRequest {
	requests := slices.Concat(
		platformRequests(section(lock, "platform"), lockFile, askerLock),
		platformRequests(section(lock, "platform-dev"), lockFile, askerLock),
	)

	return slices.DeleteFunc(requests, func(r platformRequest) bool {
		return slices.ContainsFunc(own, func(o platformRequest) bool { return o.name == r.name })
	})
}

// platformRequests returns what the keys of links that are packages of the
// platform ask for, which by asks. A constraint that is no text, or has a
// character outside printable ASCII, is skipped: a project is not trusted.
func platformRequests(links map[string]any, by string, rank askerRank) []platformRequest {
	var requests []platformRequest

	for key, value := range links {
		name, ok := platformKey(key)

		constraint, text := value.(string)
		if ok && text && isPrintable(constraint) {
			requests = append(requests, platformRequest{name: name, constraint: constraint, by: by, rank: rank})
		}
	}

	return requests
}

// conflicts returns requests as what their askers refuse.
func conflicts(requests []platformRequest) []platformRequest {
	for i := range requests {
		requests[i].conflict = true
	}

	return requests
}

// platformKey returns the package of the platform that key names, in
// lowercase, and false when it names none.
func platformKey(key string) (string, bool) {
	// Checked before the lowercasing, which turns the Kelvin sign into a k.
	if !isPrintable(key) {
		return "", false
	}

	name := strings.ToLower(key)

	return name, platformName.MatchString(name)
}

// groupRequirements returns one Requirement for each package, constraint and
// kind among requests, sorted by package and then by who asks, each with its
// askers once.
func groupRequirements(requests []platformRequest) []Requirement {
	slices.SortFunc(requests, func(a, b platformRequest) int {
		return cmp.Or(cmp.Compare(a.name, b.name), cmp.Compare(a.rank, b.rank), cmp.Compare(a.by, b.by),
			cmp.Compare(a.constraint, b.constraint))
	})

	type asked struct {
		name, constraint string
		conflict         bool
	}

	var requirements []Requirement

	found := map[asked]int{}

	for _, request := range requests {
		key := asked{name: request.name, constraint: request.constraint, conflict: request.conflict}

		i, ok := found[key]
		if !ok {
			found[key] = len(requirements)
			requirements = append(requirements, Requirement{
				Package: key.name, Constraint: key.constraint, Conflict: key.conflict, RequiredBy: []string{request.by},
			})

			continue
		}

		// The askers of one requirement come in order, so a repeated one is the
		// last.
		if by := requirements[i].RequiredBy; by[len(by)-1] != request.by {
			requirements[i].RequiredBy = append(by, request.by)
		}
	}

	return requirements
}

// simulatedPlatform returns what composer install simulates: what
// composer.lock kept, or, without that file, the block of composer.json, which
// replaces the one of the config.json in composerDir.
func simulatedPlatform(manifest, lock map[string]any, composerDir string) map[string]Simulated {
	config, by := section(manifest, "config"), SimulatedByManifest
	if _, ok := config["platform"]; !ok {
		config, by = composerConfig(composerDir), SimulatedByConfig
	}

	current := simulatedBy(section(config, "platform"), by)

	// lock is nil when the project has no composer.lock.
	if lock == nil {
		return current
	}

	kept := simulatedBy(section(lock, "platform-overrides"), SimulatedByLock)
	for name, said := range kept {
		if now, found := current[name]; found && now.Version == said.Version && now.Hidden == said.Hidden {
			kept[name] = now
		}
	}

	return kept
}

// composerConfig returns the config of the config.json in composerDir, or nil
// when there is none that phpv can read: Composer itself says what is wrong
// with it.
func composerConfig(composerDir string) map[string]any {
	if composerDir == "" {
		return nil
	}

	document, _, err := readProjectFile(composerDir, configFile)
	if err != nil {
		return nil
	}

	return section(document, "config")
}

// simulatedBy returns what the block of a simulated platform says: a version
// that is text, or false, which hides a package. Any other value is left out.
// by is the file of the block.
func simulatedBy(block map[string]any, by string) map[string]Simulated {
	var simulated map[string]Simulated

	// Sorted, so that of two keys that differ only in case the same one wins.
	for _, key := range slices.Sorted(maps.Keys(block)) {
		name, ok := platformKey(key)
		if _, repeated := simulated[name]; !ok || repeated {
			continue
		}

		said, ok := simulatedValue(block[key])
		if !ok {
			continue
		}

		if simulated == nil {
			simulated = map[string]Simulated{}
		}

		said.By = by
		simulated[name] = said
	}

	return simulated
}

// simulatedValue returns what one value of the block of a simulated platform
// says, and false when it says nothing.
func simulatedValue(value any) (Simulated, bool) {
	switch v := value.(type) {
	case string:
		return Simulated{Version: v}, isPrintable(v)
	case bool:
		return Simulated{Hidden: true}, !v
	}

	return Simulated{}, false
}

// provisions returns what packages provide or replace of the platform: the
// values of those links by the name of the package of the platform. A value
// that is no text is kept as an empty one, which no requirement can be compared
// with.
func provisions(packages []lockPackage) map[string][]string {
	provides := map[string][]string{}

	for _, pkg := range packages {
		for _, links := range []map[string]any{pkg.provide, pkg.replace} {
			for key, value := range links {
				if name, ok := platformKey(key); ok {
					text, _ := value.(string)
					provides[name] = append(provides[name], text)
				}
			}
		}
	}

	return provides
}

// Provided reports whether a package of the project stands for pkg, a package
// of the platform in lowercase, in a version that constraint admits, as a
// polyfill does. It does when one gives * or an admitted version, and it does
// not when no package stands for pkg or none of their versions is admitted.
// known is false for any other value, which only Composer can judge.
func (p Project) Provided(pkg, constraint string) (met, known bool) {
	known = true

	for _, value := range p.provides[pkg] {
		admits, sure := providedMeets(value, constraint)
		if admits {
			return true, true
		}

		known = known && sure
	}

	return false, known
}

// providedMeets reports whether a package that stands for another in the
// version of value meets constraint.
func providedMeets(value, constraint string) (met, known bool) {
	if value == "*" {
		return true, true
	}

	version, err := ParsePackageVersion(value)
	if err != nil {
		return false, false
	}

	asked, err := ParseConstraint(constraint)
	if err != nil {
		return false, false
	}

	return asked.AllowsPackage(version)
}
