package project

import (
	"context"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/phpbuild"
)

// extensionPrefix is how Composer names an extension in the platform.
const extensionPrefix = "ext-"

// anyVersion is the constraint that every version meets.
const anyVersion = "*"

// Check is the verdict on one requirement of the platform.
type Check struct {
	// Package is the name of the package of the platform, like ext-gd.
	Package string `json:"package"`
	// Constraint is the constraint on its version, as text.
	Constraint string `json:"constraint"`
	// Conflicts says that the project refuses the versions that meet the
	// constraint, and otherwise asks for one of them.
	Conflicts bool `json:"conflicts"`
	// RequiredBy are who asks, in the order of Extension.RequiredBy.
	RequiredBy []string `json:"required_by"`
	// Version is the version that the real PHP holds, or empty when it holds
	// none or phpv does not know it.
	Version string `json:"version"`
	// Simulated is the version that composer install takes the package to
	// have in place of the real one, or empty.
	Simulated string `json:"simulated"`
	// Hidden says that composer install takes the package not to be there.
	Hidden bool `json:"hidden"`
	// Install says whether composer install accepts the requirement, and Run
	// whether the real PHP meets it. Each is nil, which prints as null, when
	// phpv does not know.
	Install *bool `json:"install"`
	Run     *bool `json:"run"`

	// state is what the machine says of the extension of Package, and empty
	// for a package that is none.
	state State
	// awaits says that the extension is pending and the run has yet to turn it
	// on.
	awaits bool
	// by is the file that simulates the package, or empty.
	by string
}

// failed reports whether composer install refuses the requirement, or the real
// PHP does not meet it.
func (c Check) failed() bool {
	return isNo(c.Install) || isNo(c.Run)
}

// unknown reports whether phpv could not check the requirement. The one of an
// extension that awaits the run is known once it is turned on.
func (c Check) unknown() bool {
	return (c.Install == nil || c.Run == nil) && !c.awaits
}

// simulated reports whether the simulated platform says something of the
// package.
func (c Check) simulated() bool { return c.Simulated != "" || c.Hidden }

// isNo reports whether answer is known and is no.
func isNo(answer *bool) bool { return answer != nil && !*answer }

// verdict is yes or no, when phpv knows it.
type verdict int

const (
	unsure verdict = iota
	yes
	no
)

// answer returns v as the document says it: nil when it is not known.
func (v verdict) answer() *bool {
	if v == unsure {
		return nil
	}

	met := v == yes

	return &met
}

// presence is what a platform holds of a package.
type presence struct {
	// there says that the platform holds the package.
	there bool
	// version is its version, or empty when phpv does not know it.
	version string
	// unsure says that phpv does not know whether the package is there.
	unsure bool
}

// facts is what phpv knows of the PHP that a project is compared with.
type facts struct {
	project composer.Project
	loading loading
	// platform is what Composer saw, when it answered.
	platform composer.Platform
	answered bool
	// patch is the patch of PHP, or nil when phpv cannot read it.
	patch *phpbuild.Version
	// applied says that the run turned on what it had to: an extension that
	// is still pending then stays off.
	applied bool
}

// checkPlatform fills the requirements of report with the verdict on each, by
// what Composer says of the PHP of minor. When Composer is not there, or does
// not answer, phpv judges what it knows, and report keeps why. The error is the
// end of ctx: no other one stops a sync.
func (s *Service) checkPlatform(ctx context.Context, report *Report, minor string, f facts) error {
	platform, err := s.composer.Platform(ctx, minor)
	if ctx.Err() != nil {
		return ctx.Err()
	}

	f.platform, f.answered, report.unchecked = platform, err == nil, err
	report.Composer = platform.Composer

	for _, requirement := range f.project.Requirements {
		report.Requirements = append(report.Requirements, f.check(requirement))
	}

	return nil
}

// check returns the verdict on r.
func (f facts) check(r composer.Requirement) Check {
	check := Check{Package: r.Package, Constraint: r.Constraint, Conflicts: r.Conflict, RequiredBy: r.RequiredBy}

	if name, found := extensionName(r.Package); found {
		check.state, _ = f.loading.state(name)
		check.awaits = check.state == Pending && !f.applied
	}

	present := f.real(r.Package, check.state)
	check.Version = present.version
	check.Run = f.meets(r, present).answer()
	check.Install = check.Run

	if simulated, found := f.simulatedOf(r.Package, present); found {
		check.Simulated, check.Hidden, check.by = simulated.Version, simulated.Hidden, simulated.By
		check.Install = f.meets(r, presence{there: !simulated.Hidden, version: simulated.Version}).answer()
	}

	return check
}

// real returns what the real PHP holds of pkg, whose extension, if it is one,
// is in state. PHP does not load a pending extension yet, so phpv knows nothing
// of it until the run turns it on.
func (f facts) real(pkg string, state State) presence {
	switch {
	case state == Pending && !f.applied:
		return presence{unsure: true}
	case !f.answered:
		return f.withoutComposer(pkg, state)
	}

	version, found := f.platform.Version(pkg)
	if !found {
		return presence{}
	}

	return presence{there: true, version: version.String()}
}

// withoutComposer returns what phpv knows of pkg when Composer says nothing:
// the version of PHP, and whether an extension is on.
func (f facts) withoutComposer(pkg string, state State) presence {
	switch {
	case pkg == "php" || pkg == "php-64bit":
		present := presence{there: true}
		if f.patch != nil {
			present.version = f.patch.String()
		}

		return present
	case state == "":
		return presence{unsure: true}
	default:
		return presence{there: state == Active || state == BuiltIn}
	}
}

// simulatedOf returns what the simulated platform says of pkg, which the real
// PHP holds as present says. As Composer does, a simulated version of PHP is the
// one of each php-* package that PHP has and nothing else says of.
func (f facts) simulatedOf(pkg string, present presence) (composer.Simulated, bool) {
	if simulated, found := f.project.Simulated[pkg]; found {
		return simulated, true
	}

	php, found := f.project.Simulated["php"]

	return php, found && !php.Hidden && present.there && strings.HasPrefix(pkg, "php-")
}

// meets returns whether a platform that holds present meets r. A package of the
// project that provides or replaces another stands for it, as a polyfill does.
func (f facts) meets(r composer.Requirement, present presence) verdict {
	if r.Conflict {
		return avoids(r.Constraint, present)
	}

	admitted := no
	if present.there {
		admitted = admits(r.Constraint, present.version)
	}

	if admitted == yes {
		return yes
	}

	switch met, sure := f.project.Provided(r.Package, r.Constraint); {
	case !sure:
		return unsure
	case met:
		return yes
	case present.unsure:
		return unsure
	default:
		return admitted
	}
}

// avoids returns whether a platform that holds present has no version that
// constraint refuses.
func avoids(constraint string, present presence) verdict {
	switch {
	case present.unsure:
		return unsure
	case !present.there:
		return yes
	}

	switch admits(constraint, present.version) {
	case yes:
		return no
	case no:
		return yes
	case unsure:
	}

	return unsure
}

// admits returns whether the version of a package, empty when phpv does not
// know it, meets constraint.
func admits(constraint, version string) verdict {
	if strings.TrimSpace(constraint) == anyVersion {
		return yes
	}

	asked, err := composer.ParseConstraint(constraint)
	if err != nil {
		return unsure
	}

	read, err := composer.ParsePackageVersion(version)
	if err != nil {
		return unsure
	}

	switch met, sure := asked.AllowsPackage(read); {
	case !sure:
		return unsure
	case met:
		return yes
	default:
		return no
	}
}

// hasExtensions reports whether the project of p says something of an
// extension.
func hasExtensions(p composer.Project) bool {
	return len(p.Extensions) > 0 || slices.ContainsFunc(p.Requirements, func(r composer.Requirement) bool {
		return strings.HasPrefix(r.Package, extensionPrefix)
	})
}
