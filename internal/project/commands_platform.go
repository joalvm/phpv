package project

import (
	"errors"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpexec"
)

// The commands that bring Composer back, or show why it does not answer.
const (
	commandInstallComposer = "phpv install composer"
	commandShowPlatform    = "composer show --platform"
)

// printChecks prints what checks, requirements of report, say: a warning for
// each package that the PHP does not meet, and one for what phpv could not
// check.
func (c commands) printChecks(report Report, checks []Check) error {
	for _, ofOne := range byPackage(checks) {
		if err := c.warnPackage(report.PHP, ofOne); err != nil {
			return err
		}
	}

	return c.warnUnchecked(report, checks)
}

// byPackage returns checks in runs of the same package.
func byPackage(checks []Check) [][]Check {
	var runs [][]Check

	for rest := checks; len(rest) > 0; {
		next := slices.IndexFunc(rest, func(check Check) bool { return check.Package != rest[0].Package })
		if next < 0 {
			next = len(rest)
		}

		runs, rest = append(runs, rest[:next]), rest[next:]
	}

	return runs
}

// Warnings returns what the platform of report says that no row of a list of
// its extensions does, what phpv sync --check prints under its table: one
// printer for each warning, which prints nothing when there is none.
func Warnings(texts *i18n.Translator, report Report) []func(*console.Console) error {
	checks := unsaid(report)

	var warnings []func(*console.Console) error

	for _, ofOne := range byPackage(checks) {
		warnings = append(warnings, func(out *console.Console) error {
			return commands{out: out, texts: texts}.warnPackage(report.PHP, ofOne)
		})
	}

	return append(warnings, func(out *console.Console) error {
		return commands{out: out, texts: texts}.warnUnchecked(report, checks)
	})
}

// warnPackage prints why php does not meet checks, the requirements of one
// package, when it does not. What the header, or the warning of a missing
// extension, says already is not said again.
func (c commands) warnPackage(php PHP, checks []Check) error {
	failed := slices.DeleteFunc(slices.Clone(checks), func(check Check) bool { return !check.failed() })
	if len(failed) == 0 {
		return nil
	}

	first := failed[0]

	switch {
	case first.simulated():
		return c.warnSimulated(php, failed)
	case first.state == NotLoaded:
		return c.warnUnloaded(php, first)
	case isPHPPackage(first.Package) && php.refused():
		return nil
	case first.Version != "":
		return c.warnVersion(php, failed)
	case first.state == "":
		return c.out.Warning("project.requirement_absent",
			first.RequiredBy[0], packageLabel(first.Package), first.Constraint, php.Minor)
	default:
		return nil
	}
}

// warnVersion prints who asks for another version of a package than the one
// that php has, how many more do, and that phpv cannot change it.
func (c commands) warnVersion(php PHP, failed []Check) error {
	first := failed[0]

	key := "project.requirement_version"
	if first.Conflicts {
		key = "project.requirement_conflicts"
	}

	err := c.out.Warning(key, first.RequiredBy[0], packageLabel(first.Package), first.Constraint, php.Minor, first.Version)
	if err != nil {
		return err
	}

	if more := len(askersOf(failed)) - 1; more > 0 {
		if err := c.out.Aside(c.texts.Plural("project.requirement_more", more), more); err != nil {
			return err
		}
	}

	return c.out.Aside("project.requirement_fixed")
}

// warnUnloaded prints that php does not load the extension of check.
func (c commands) warnUnloaded(php PHP, check Check) error {
	err := c.out.Warning("project.requirement_not_loaded", check.RequiredBy[0], packageLabel(check.Package), php.Minor)
	if err != nil {
		return err
	}

	return c.out.Aside("project.requirement_library")
}

// warnSimulated prints what the simulated platform hides: a requirement that
// composer install refuses by what that platform says, or one that it accepts
// and php does not meet.
func (c commands) warnSimulated(php PHP, failed []Check) error {
	refused := slices.IndexFunc(failed, func(check Check) bool { return isNo(check.Install) })
	if refused < 0 {
		return c.warnPasses(php, failed[0])
	}

	check := failed[refused]

	var err error
	if check.Hidden {
		err = c.out.Warning("project.simulated_hidden", check.by, check.Package, check.RequiredBy[0])
	} else {
		err = c.out.Warning("project.simulated_refused", check.by, check.Package, check.Simulated, check.RequiredBy[0])
	}

	if err != nil {
		return err
	}

	return c.out.Next(simulatedFix(check.by))
}

// simulatedFix returns the key of what changes the platform that the file by
// simulates.
func simulatedFix(by string) string {
	switch by {
	case composer.SimulatedByLock:
		return "project.simulated_fix_lock"
	case composer.SimulatedByConfig:
		return "project.simulated_fix_config"
	default:
		return "project.simulated_fix"
	}
}

// warnPasses prints that composer install accepts check by the version that it
// simulates, and that what runs later uses php.
func (c commands) warnPasses(php PHP, check Check) error {
	var err error
	if check.Hidden {
		err = c.out.Warning("project.simulated_hidden_passes", check.by, check.Package)
	} else {
		err = c.out.Warning("project.simulated_passes", check.by, check.Package, check.Simulated)
	}

	if err != nil {
		return err
	}

	return c.out.Aside("project.simulated_run", php.Version)
}

// warnUnchecked prints what of checks phpv could not check, why, and what to
// run about it.
func (c commands) warnUnchecked(report Report, checks []Check) error {
	var names console.Names

	for _, check := range checks {
		if label := askedLabel(check); check.unknown() && !check.failed() && !slices.Contains(names, label) {
			names = append(names, label)
		}
	}

	if len(names) == 0 {
		return nil
	}

	var err error

	command := commandShowPlatform

	switch {
	case report.unchecked == nil:
		return c.out.Warning("project.unchecked_unreadable", names)
	case errors.Is(report.unchecked, composer.ErrNotInstalled):
		command = commandInstallComposer
		err = c.out.Warning("project.unchecked_no_composer", names)
	default:
		err = c.out.Warning("project.unchecked_failed", report.PHP.Minor, names)
	}

	if err != nil {
		return err
	}

	return c.out.Next("project.unchecked_next", command)
}

// checksOfPending returns the checks of after of the packages whose extension
// was pending in before, which the run had yet to turn on.
func checksOfPending(before, after []Check) []Check {
	pending := map[string]bool{}

	for _, check := range before {
		if check.state == Pending {
			pending[check.Package] = true
		}
	}

	return slices.DeleteFunc(slices.Clone(after), func(check Check) bool { return !pending[check.Package] })
}

// failedLabel returns how a sentence names the requirement of check that fails:
// what the project refuses has no constraint to meet.
func failedLabel(check Check) string {
	if check.Conflicts {
		return packageLabel(check.Package)
	}

	return askedLabel(check)
}

// refusedByComposer returns how a sentence names the requirements of checks that
// composer install refuses though the real PHP may meet them, each once.
func refusedByComposer(checks []Check) console.Names {
	var labels console.Names

	for _, check := range checks {
		if label := failedLabel(check); isNo(check.Install) && !isNo(check.Run) && !slices.Contains(labels, label) {
			labels = append(labels, label)
		}
	}

	return labels
}

// unmet returns how the end of a sync names the requirements of report that
// its PHP does not meet, each once, but the extensions that names holds already,
// and the PHP, when the header says that it does not meet the project.
func unmet(report Report, names []string) []string {
	var labels []string

	for _, check := range report.Requirements {
		label := askedLabel(check)
		if check.Version == "" || check.Conflicts {
			label = packageLabel(check.Package)
		}

		if isNo(check.Run) && !saidAlready(report.PHP, check, names) && !slices.Contains(labels, label) {
			labels = append(labels, label)
		}
	}

	return labels
}

// saidAlready reports whether the end of a sync says check without naming it:
// its extension is one of names, or it is the PHP that php, as the header says,
// does not meet.
func saidAlready(php PHP, check Check, names []string) bool {
	if name, found := extensionName(check.Package); found && slices.Contains(names, name) {
		return true
	}

	return isPHPPackage(check.Package) && php.refused()
}

// askersOf returns who asks for checks, each once.
func askersOf(checks []Check) []string {
	var askers []string

	for _, check := range checks {
		askers = append(askers, check.RequiredBy...)
	}

	slices.Sort(askers)

	return slices.Compact(askers)
}

// extensionName returns the name of the extension that the package pkg of the
// platform is, and false when it is none.
func extensionName(pkg string) (string, bool) {
	name, found := strings.CutPrefix(pkg, extensionPrefix)

	return phpexec.ExtensionName(name), found
}

// isPHPPackage reports whether pkg is PHP itself.
func isPHPPackage(pkg string) bool { return pkg == "php" || pkg == "php-64bit" }

// packageLabel returns how a sentence names a package of the platform: PHP by
// its name, an extension by its own, and the others as Composer does.
func packageLabel(pkg string) string {
	if pkg == "php" {
		return "PHP"
	}

	if name, found := extensionName(pkg); found {
		return name
	}

	return pkg
}

// askedLabel returns how a list names check: its package, with its constraint
// when that says something.
func askedLabel(check Check) string {
	if check.Constraint == anyVersion {
		return packageLabel(check.Package)
	}

	return packageLabel(check.Package) + " " + check.Constraint
}
