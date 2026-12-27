package project

import (
	"slices"
	"strconv"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// PrintHeader prints into out what the project of report asks for and what its
// PHP gives it, the header that phpv sync prints.
func PrintHeader(out *console.Console, texts *i18n.Translator, report Report) error {
	return commands{out: out, texts: texts}.printHeader(report)
}

// PrintRefusal prints into out why the PHP of report does not meet the
// project, the warning that phpv sync gives before it offers another one.
func PrintRefusal(out *console.Console, texts *i18n.Translator, report Report) error {
	return commands{out: out, texts: texts}.warnPHP(report.PHP)
}

// PrintNotLoaded prints into out an error for each extension of left, the ones
// that PHP could not load, with what PHP said.
func PrintNotLoaded(out *console.Console, texts *i18n.Translator, left []phpini.NotLoadedExtension) error {
	return commands{out: out, texts: texts}.printNotLoaded(left)
}

// printHeader prints what the project asks for and what the PHP gives it: its
// name, the PHP it asks for, the active PHP, the Composer that answered, and
// the extensions. With no PHP there is no Composer to answer and none to say
// which extensions it builds in, so it stops at the active PHP.
func (c commands) printHeader(report Report) error {
	if err := c.out.Topic(console.BadgeSync, "console.value", console.Name(report.Project)); err != nil {
		return err
	}

	lines := []console.Leader{
		{Label: console.Text{Key: "project.header_php_asks"}, Datum: c.asksDatum(report.PHP)},
		c.activeLine(report.PHP),
	}

	if report.PHP.Minor != "" {
		phar := console.Leader{Label: console.Text{Key: "project.header_composer"}, State: console.None()}
		if report.Composer != "" {
			phar.Datum, phar.State = []console.Piece{{Text: console.Value(report.Composer)}}, console.State{}
		}

		datum, state := c.lackingDatum(report)
		lines = append(lines, phar, console.Leader{Label: console.Text{Key: "project.header_extensions"}, Datum: datum, State: state})
	}

	for _, line := range lines {
		if err := c.out.Leader(line); err != nil {
			return err
		}
	}

	return nil
}

// lackingDatum returns the line of the extensions: how many the project asks
// for and how many of them the PHP does not give, or, when it gives them all,
// the count of extensionsDatum.
func (c commands) lackingDatum(report Report) ([]console.Piece, console.State) {
	lacking := 0

	for _, extension := range report.Extensions {
		if slices.ContainsFunc(report.Requirements, func(check Check) bool { return misses(check, extension.Name) }) {
			lacking++
		}
	}

	if lacking == 0 {
		return c.extensionsDatum(report.Extensions)
	}

	count := console.Toned{Text: c.texts.Text(c.texts.Plural("project.lacking", lacking), lacking), Tone: console.ToneWarning}
	total := console.Name(strconv.Itoa(len(report.Extensions)))

	return []console.Piece{console.Plain("project.lacking_of", total, count)}, console.State{}
}

// asksDatum returns the datum of the line of the PHP that the project asks
// for: its constraint, or that it does not say, and the version that it is
// made for.
func (c commands) asksDatum(php PHP) []console.Piece {
	datum := []console.Piece{console.Faint("project.does_not_say")}
	if php.Requires != "" {
		datum = []console.Piece{{Text: console.Value(php.Requires), Tone: console.ToneStrong}}
	}

	if php.Platform != "" {
		datum = append(datum, console.Faint("project.made_for", php.Platform))
	}

	return datum
}

// activeLine returns the line of the active PHP, which the project is compared
// with: its patch, and whether it meets the project when phpv can tell. With
// no PHP, it says none.
func (c commands) activeLine(php PHP) console.Leader {
	line := console.Leader{
		Label: console.Text{Key: "project.header_php_active"},
		Datum: []console.Piece{{Text: console.Value(php.Version)}},
	}

	if php.Minor == "" {
		return console.Leader{Label: line.Label, State: console.None()}
	}

	switch {
	case php.Meets == nil:
	case *php.Meets:
		line.State = console.Meets()
	default:
		line.State = console.DoesNotMeet()
	}

	return line
}

// extensionsDatum returns the datum and the state of the line of the
// extensions that the project asks for: how many, and how many of them PHP
// builds in, or that every one is on.
func (c commands) extensionsDatum(extensions []Extension) ([]console.Piece, console.State) {
	total, builtIn, on := len(extensions), 0, 0

	for _, extension := range extensions {
		switch extension.State {
		case BuiltIn:
			builtIn++
			on++
		case Active:
			on++
		case Pending, OffInVersion, NotLoaded, Missing:
		}
	}

	switch {
	case total == 0:
		return []console.Piece{console.Faint("project.none")}, console.State{}
	case builtIn == total:
		return []console.Piece{console.Plain(c.texts.Plural("project.all_built_in", total), console.Name(strconv.Itoa(total)))}, console.State{}
	case on == total:
		return []console.Piece{console.Plain("project.active_all", total, total)}, activeState(total)
	default:
		return []console.Piece{console.Plain("project.asks_built_in", console.Name(strconv.Itoa(total)), builtIn)}, console.State{}
	}
}

// activeState returns the state of the line where every one of total extensions
// is on: the word of one, or of several.
func activeState(total int) console.State {
	if total == 1 {
		return console.Active()
	}

	return console.ActiveAll()
}

// warnProject prints why the PHP does not meet the project of report, and
// then what it does not meet of the platform.
func (c commands) warnProject(report Report) error {
	if err := c.warnPHP(report.PHP); err != nil {
		return err
	}

	return c.printChecks(report, report.Requirements)
}

// warnPHP prints why the PHP does not meet the project, when it does not. Of
// the packages that refuse it, it names the first one with its constraint, and
// counts the others.
func (c commands) warnPHP(php PHP) error {
	if !php.refused() {
		return nil
	}

	switch php.Why {
	case WhyNewer:
		return c.out.Warning("project.php_newer", php.Minor)
	case WhyOlder:
		return c.out.Warning("project.php_older", php.Minor)
	case WhyPackages:
		return c.warnRefused(php)
	case WhyNotAdmitted:
	}

	return c.out.Warning("project.php_not_admitted", php.Minor)
}

// warnRefused prints that a package refuses the PHP, and how many more do.
func (c commands) warnRefused(php PHP) error {
	first, more := php.RefusedBy[0], len(php.RefusedBy)-1

	key, constraint := "project.php_package", first.Requires
	if first.Conflicts != "" {
		key, constraint = "project.php_package_conflicts", first.Conflicts
	}

	if err := c.out.Warning(key, first.Package, constraint, php.Minor); err != nil || more == 0 {
		return err
	}

	return c.out.Aside(c.texts.Plural("project.php_package_more", more), more)
}
