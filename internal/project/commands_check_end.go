package project

import (
	"cmp"
	"slices"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpbuild"
)

// finishCheck prints how --check ends, and its document. A project that cannot
// run ends with console.ErrIncomplete.
func (c commands) finishCheck(report Report, rows []checked, named string) error {
	failed := failedLabels(report.Requirements)
	refused := refusedByComposer(report.Requirements)
	// Nothing awaits a run here, so what has no answer could not be checked.
	unchecked := slices.ContainsFunc(report.Requirements, Check.unknown)

	ready := yes

	var err error

	switch {
	case len(failed) > 0:
		ready, err = no, c.printRefusal(report, rows, named, failed)
	case len(refused) > 0:
		ready, err = no, c.out.Problem(keyRefused, refused)
	case unchecked:
		ready, err = unsure, c.out.Info(keyChecked)
	default:
		err = c.out.Done(keyHasEverything)
	}

	if err != nil {
		return err
	}

	document := checkDocument{Report: report, Ready: ready.answer()}
	if ready == no {
		return c.out.Incomplete(document, console.ErrIncomplete)
	}

	return c.out.Document(document)
}

// failedLabels names each requirement of checks that PHP does not meet, once,
// PHP before the rest.
func failedLabels(checks []Check) console.Names {
	ordered := slices.Clone(checks)
	slices.SortStableFunc(ordered, func(a, b Check) int {
		return cmp.Compare(rankOfPackage(a.Package), rankOfPackage(b.Package))
	})

	var labels console.Names

	for _, check := range ordered {
		label := failedLabel(check)

		if isNo(check.Run) && !slices.Contains(labels, label) {
			labels = append(labels, label)
		}
	}

	return labels
}

// rankOfPackage puts PHP before every other package of the platform.
func rankOfPackage(pkg string) int {
	if isPHPPackage(pkg) {
		return 0
	}

	return 1
}

// lackedExtensions returns the names of the extensions that PHP does not give,
// and false when something else fails too.
func lackedExtensions(checks []Check) (console.Names, bool) {
	var names console.Names

	for _, check := range checks {
		if !isNo(check.Run) {
			continue
		}

		name, unmet := unmetExtension(check)
		if !unmet || check.Version != "" {
			return nil, false
		}

		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}

	return names, true
}

// printRefusal prints that the project cannot run, and what to do about it.
// failed are the labels of the requirements that PHP does not meet.
func (c commands) printRefusal(report Report, rows []checked, named string, failed console.Names) error {
	var err error

	if names, only := lackedExtensions(report.Requirements); only {
		err = c.out.Problem(c.texts.Plural("project.check_lacks", len(names)), len(names), names)
	} else {
		err = c.out.Problem(c.texts.Plural("project.check_refuses", len(failed)), len(failed), failed)
	}

	if err != nil {
		return err
	}

	if err := c.printWayOut(report.PHP, rows, named); err != nil {
		return err
	}

	return c.printWaysOfRows(report.PHP.Minor, rows)
}

// printWayOut prints, in one line, what to do about the PHP or the extensions
// that are off, and which ones come from PECL. With nothing to say, it prints
// nothing. named is the minor version of --php, which the command needs too.
func (c commands) printWayOut(php PHP, rows []checked, named string) error {
	off, pecl := waysOfExtensions(rows)

	var ways []console.Text

	switch {
	case php.refused():
		ways = append(ways, console.Text{Key: "project.check_next_php"})
	case off > 0:
		command := "phpv sync"
		if named != "" {
			command += " --" + flagPHP + " " + named
		}

		ways = append(ways, console.Text{Key: c.texts.Plural("project.check_next_enable", off), Args: []any{command}})
	}

	if len(pecl) > 0 {
		ways = append(ways, console.Text{Key: c.texts.Plural("project.check_next_pecl", len(pecl)), Args: []any{pecl}})
	}

	switch len(ways) {
	case 0:
		return nil
	case 1:
		return c.out.Next(ways[0].Key, ways[0].Args...)
	default:
		return c.out.Next("project.check_next_both", ways[0], ways[1])
	}
}

// waysOfExtensions returns how many of the extensions of rows that PHP does
// not give are off, and the names of the ones that come from PECL.
func waysOfExtensions(rows []checked) (off int, pecl console.Names) {
	for _, row := range rows {
		switch {
		case row.unmet == nil:
		case row.State == Pending:
			off++
		case row.State == Missing && phpbuild.SourceOf(row.Name) == phpbuild.SourcePECL:
			pecl = append(pecl, row.Name)
		}
	}

	return off, pecl
}

// printWaysOfRows prints what one line cannot say for every extension: the
// command that turns on each one that the settings of the version of minor turn
// off, and why one does not load.
func (c commands) printWaysOfRows(minor string, rows []checked) error {
	for _, row := range rows {
		if row.unmet != nil && row.State == OffInVersion {
			if err := c.out.Next("project.off_in_version_next", row.Name, minor); err != nil {
				return err
			}
		}
	}

	if !slices.ContainsFunc(rows, func(row checked) bool { return row.unmet != nil && row.State == NotLoaded }) {
		return nil
	}

	return c.out.Detail("project.requirement_library")
}
