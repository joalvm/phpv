package project

import (
	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/phpbuild"
)

// Why says why a PHP that does not meet the project does not.
type Why string

// The reasons that a PHP does not meet a project, in the order that the
// warning about it checks them.
const (
	// WhyNewer is a PHP newer than every version that meets the project.
	WhyNewer Why = "newer"
	// WhyOlder is a PHP older than every version that meets the project.
	WhyOlder Why = "older"
	// WhyPackages is a PHP that the project itself admits and a package
	// refuses.
	WhyPackages Why = "packages"
	// WhyNotAdmitted is a PHP that the project does not admit in any other
	// way.
	WhyNotAdmitted Why = "not_admitted"
)

// Refusal is a package that refuses a PHP.
type Refusal struct {
	// Package is the name of the package, like acme/old.
	Package string `json:"package"`
	// Requires is the constraint of PHP that the package asks for, or empty
	// when it refuses the PHP by what it conflicts with.
	Requires string `json:"requires"`
	// Conflicts is the constraint of PHP that the package conflicts with, or
	// empty when it refuses the PHP by what it asks for.
	Conflicts string `json:"conflicts"`
}

// PHP is the PHP that a project asks for and the one that it is compared
// with.
type PHP struct {
	// Requires is the constraint of PHP of the project, or empty when it
	// says nothing.
	Requires string `json:"requires"`
	// Platform is the version of config.platform.php, or empty when
	// composer.json sets none.
	Platform string `json:"platform"`
	// Version is the patch of the PHP that the project is compared with, or
	// its minor version when phpv cannot read the patch.
	Version string `json:"version"`
	// Meets says whether Version meets the project. It is nil, which prints
	// as null, when phpv cannot read the patch, and when nothing refuses
	// Version but the project says nothing about PHP, or phpv cannot read a
	// constraint of its own.
	Meets *bool `json:"meets"`
	// RefusedBy are the packages that ask for another PHP or conflict with
	// Version, never nil. A constraint of a package that phpv cannot read
	// refuses nothing.
	RefusedBy []Refusal `json:"refused_by"`

	// Minor is the minor version that the project is compared with.
	Minor string `json:"-"`
	// Why is the reason that Version does not meet the project, when Meets
	// is false.
	Why Why `json:"-"`
}

// refused reports whether the PHP does not meet the project.
func (p PHP) refused() bool { return p.Meets != nil && !*p.Meets }

// packageRule is a constraint of PHP of a package of the project, as the
// refusal of a PHP that breaks it.
type packageRule struct {
	Refusal
	constraint composer.Constraint
}

// refuses reports whether the package refuses v.
func (p packageRule) refuses(v phpbuild.Version) bool {
	return p.constraint.Allows(v) == (p.Conflicts != "")
}

// rules is what a project asks of the version of PHP.
type rules struct {
	// own are the constraints of the project itself.
	own []composer.Constraint
	// unreadable says that phpv cannot read one of them.
	unreadable bool
	// packages are the constraints of the packages that phpv can read.
	packages []packageRule
	// platform is the version that the project is made for, or nil.
	platform *phpbuild.Version
}

// readRules reads the constraints of PHP of the project.
func readRules(p composer.Project) rules {
	r := rules{platform: p.Platform}

	for _, text := range p.PHP {
		constraint, err := composer.ParseConstraint(text)
		if err != nil {
			r.unreadable = true

			continue
		}

		r.own = append(r.own, constraint)
	}

	for _, pkg := range p.Packages {
		if constraint, err := composer.ParseConstraint(pkg.Constraint); err == nil {
			refusal := Refusal{Package: pkg.Package, Requires: pkg.Constraint}
			if pkg.Conflict {
				refusal = Refusal{Package: pkg.Package, Conflicts: pkg.Constraint}
			}

			r.packages = append(r.packages, packageRule{Refusal: refusal, constraint: constraint})
		}
	}

	return r
}

// judge compares the project, whose constraints are r, with the PHP of the
// minor version, whose patch is patch, or nil when phpv could not read it.
func judge(p composer.Project, r rules, minor string, patch *phpbuild.Version) PHP {
	php := PHP{Version: minor, Minor: minor, RefusedBy: []Refusal{}}

	if len(p.PHP) > 0 {
		php.Requires = p.PHP[0]
	}

	if p.Platform != nil {
		php.Platform = p.Platform.String()
	}

	if patch == nil {
		return php
	}

	php.Version = patch.String()
	php.RefusedBy = r.refusing(*patch)

	meets := r.admits(*patch) && len(php.RefusedBy) == 0
	if meets && (len(p.PHP) == 0 || r.unreadable) {
		return php
	}

	php.Meets = &meets

	if !meets {
		php.Why = r.why(*patch)
	}

	return php
}

// admits reports whether v meets every constraint of the project itself.
func (r rules) admits(v phpbuild.Version) bool {
	for _, constraint := range r.own {
		if !constraint.Allows(v) {
			return false
		}
	}

	return true
}

// refusing returns the packages that refuse v, never nil.
func (r rules) refusing(v phpbuild.Version) []Refusal {
	refusals := []Refusal{}

	for _, pkg := range r.packages {
		if pkg.refuses(v) {
			refusals = append(refusals, pkg.Refusal)
		}
	}

	return refusals
}

// hasMinor reports whether some patch of the minor version meets the project
// and all its packages.
func (r rules) hasMinor(major, minor int) bool {
	return len(r.meeting(major, minor)) > 0
}

// meeting returns the patch versions of the minor version that meet the
// project and all its packages, among those that probePatches counts.
func (r rules) meeting(major, minor int) []phpbuild.Version {
	var found []phpbuild.Version

	for patch := 0; patch <= probePatches; patch++ {
		if probe := (phpbuild.Version{Major: major, Minor: minor, Patch: patch}); r.meets(probe) {
			found = append(found, probe)
		}
	}

	return found
}

// meets reports whether v meets the project and all its packages.
func (r rules) meets(v phpbuild.Version) bool {
	return r.admits(v) && len(r.refusing(v)) == 0
}

// The versions that why looks at, to know where the versions that meet the
// project are: every patch of every minor version up to these, from PHP 0
// to the one after the major version of the PHP that it explains. PHP
// publishes far fewer.
const (
	probeMinors  = 40
	probePatches = 60
)

// why returns the reason that v, which does not meet the project, does not:
// it is newer than every version that meets the project, or older than all of
// them. When the project itself admits v, a package refuses it, and in any
// other case the project does not admit it.
func (r rules) why(v phpbuild.Version) Why {
	if r.admits(v) {
		return WhyPackages
	}

	older, newer := r.around(v)

	switch {
	case older && !newer:
		return WhyNewer
	case newer && !older:
		return WhyOlder
	default:
		return WhyNotAdmitted
	}
}

// around reports whether some version that meets the project and all its
// packages is older than v, and whether some is newer.
func (r rules) around(v phpbuild.Version) (older, newer bool) {
	for major := 0; major <= v.Major+1; major++ {
		for minor := 0; minor <= probeMinors; minor++ {
			for _, probe := range r.meeting(major, minor) {
				older = older || probe.Compare(v) < 0
				newer = newer || probe.Compare(v) > 0
			}
		}
	}

	return older, newer
}
