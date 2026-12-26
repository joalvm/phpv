package project

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpbuild"
)

// The least widths of the columns of the table of --check: the name and the
// state of an extension.
const (
	checkNameWidth  = 14
	checkStateWidth = 12
)

// checkDocument is the document of phpv sync --check: the report, and whether
// the project can run, which is null when something could not be checked.
type checkDocument struct {
	Report
	Ready *bool `json:"ready"`
}

// checked is an extension of the table of --check.
type checked struct {
	Extension

	// unmet is the requirement of the extension that PHP does not meet, or nil.
	unmet *Check
}

// group orders the rows of the table: the ones that PHP does not meet, then the
// others, and the ones that PHP builds in last.
func (r checked) group() int {
	switch {
	case r.unmet != nil:
		return 0
	case r.State == BuiltIn:
		return 2
	default:
		return 1
	}
}

// check prints how the PHP stands to the project, for CI and for who only
// looks: it asks nothing, writes nothing and takes no lock. It returns
// console.ErrIncomplete when the project cannot run.
func (c commands) check(ctx context.Context, opts options) error {
	dir, err := c.getwd()
	if err != nil {
		return fmt.Errorf("read the working folder: %w", err)
	}

	s, err := c.service()
	if err != nil {
		return err
	}

	// Nothing is turned on, so what is pending stays off.
	report, err := s.Inspect(ctx, Request{Dir: dir, Version: opts.version, applied: true})
	if err != nil {
		return err
	}

	rows := checkRows(report)
	if err := c.printCheckHeader(report, rows, opts.version); err != nil {
		return err
	}

	if err := c.printCheckTable(report.PHP.Minor, rows); err != nil {
		return err
	}

	if err := c.printChecks(report, unsaid(report)); err != nil {
		return err
	}

	return c.finishCheck(report, rows, opts.version)
}

// checkRows returns the rows of the table of report, each group by name.
func checkRows(report Report) []checked {
	rows := make([]checked, 0, len(report.Extensions))

	for _, extension := range report.Extensions {
		row := checked{Extension: extension}

		i := slices.IndexFunc(report.Requirements, func(check Check) bool {
			name, unmet := unmetExtension(check)

			return unmet && name == extension.Name
		})
		if i >= 0 {
			row.unmet = &report.Requirements[i]
		}

		rows = append(rows, row)
	}

	slices.SortStableFunc(rows, func(a, b checked) int { return cmp.Compare(a.group(), b.group()) })

	return rows
}

// unmetExtension returns the name of the extension that check asks for and PHP
// does not give, and false for any other requirement.
func unmetExtension(check Check) (string, bool) {
	name, found := extensionName(check.Package)

	return name, found && !check.Conflicts && isNo(check.Run)
}

// unsaid returns the requirements of report that no row of the table says: all
// but the ones of an extension of the table that PHP does not give, unless the
// settings of composer.json simulate it.
func unsaid(report Report) []Check {
	return slices.DeleteFunc(slices.Clone(report.Requirements), func(check Check) bool {
		name, unmet := unmetExtension(check)

		return unmet && !check.simulated() &&
			slices.ContainsFunc(report.Extensions, func(e Extension) bool { return e.Name == name })
	})
}

// printCheckHeader prints the header of --check, which names the Composer that
// answered and counts the extensions that are lacking.
func (c commands) printCheckHeader(report Report, rows []checked, named string) error {
	if err := c.out.Topic(console.BadgeSync, "console.value", console.Name(report.Project)); err != nil {
		return err
	}

	phar := console.Leader{Label: console.Text{Key: "project.header_composer"}, State: console.None()}
	if report.Composer != "" {
		phar.Datum, phar.State = []console.Piece{{Text: console.Value(report.Composer)}}, console.State{}
	}

	datum, state := c.lackingDatum(rows, report.Extensions)
	lines := []console.Leader{
		{Label: console.Text{Key: "project.header_php_asks"}, Datum: c.asksDatum(report.PHP)},
		c.activeLine(report.PHP, named),
		phar,
		{Label: console.Text{Key: "project.header_extensions"}, Datum: datum, State: state},
	}

	for _, line := range lines {
		if err := c.out.Leader(line); err != nil {
			return err
		}
	}

	return nil
}

// lackingDatum returns the line of the extensions of --check: how many the
// project asks for and how many PHP does not give, or, when it gives them all,
// the line of a sync.
func (c commands) lackingDatum(rows []checked, extensions []Extension) ([]console.Piece, console.State) {
	lacking := 0

	for _, row := range rows {
		if row.unmet != nil {
			lacking++
		}
	}

	if lacking == 0 {
		return c.extensionsDatum(extensions)
	}

	count := console.Toned{Text: c.texts.Text(c.texts.Plural("project.lacking", lacking), lacking), Tone: console.ToneWarning}

	return []console.Piece{console.Plain("project.lacking_of", console.Name(strconv.Itoa(len(rows))), count)}, console.State{}
}

// printCheckTable prints every extension that the project asks for: its name,
// what the PHP of minor has of it, and who asks.
func (c commands) printCheckTable(minor string, rows []checked) error {
	if len(rows) == 0 {
		return nil
	}

	table := [][]console.Cell{{
		{Text: c.texts.Text("project.column_extension")},
		{Text: c.texts.Text("project.column_in_php", minor)},
		{Text: c.texts.Text("project.column_asked_for_by")},
	}}

	for _, row := range rows {
		table = append(table, []console.Cell{
			{Text: row.Name},
			c.extensionCell(row),
			{Text: c.askers(row.RequiredBy), Tone: console.ToneFaint},
		})
	}

	return c.out.Columns(table, checkNameWidth, checkStateWidth)
}

// extensionCell returns what the PHP has of the extension of row: the version that
// it has and the one that is asked, or the word that phpv ext list says.
func (c commands) extensionCell(row checked) console.Cell {
	if row.unmet != nil && row.unmet.Version != "" {
		text := c.texts.Text("project.cell_version", row.unmet.Version, row.unmet.Constraint)

		return console.Cell{Text: text, Tone: console.ToneWarning}
	}

	key, tone := stateWord(row.Extension)

	return console.Cell{Text: c.texts.Text(key), Tone: tone}
}

// stateWord returns the key of the word that says the state of extension, and
// its tone.
func stateWord(extension Extension) (string, console.Tone) {
	switch extension.State {
	case Pending, OffInVersion:
		return "phpini.load_off", console.ToneFaint
	case NotLoaded:
		return "phpini.load_not_loaded", console.ToneBad
	case Active:
		return "phpini.load_active", console.ToneGood
	case Missing:
		return missingWord(extension.Name), console.ToneWarning
	case BuiltIn:
	}

	return "phpini.load_built_in", console.TonePlain
}

// missingWord returns the key of the word of the extension name, which the PHP
// has no DLL for.
func missingWord(name string) string {
	switch phpbuild.SourceOf(name) {
	case phpbuild.SourcePECL:
		return "phpini.load_missing"
	case phpbuild.SourceNotOnWindows:
		return "project.cell_not_on_windows"
	case phpbuild.SourceUnknown:
	}

	return "project.cell_unknown"
}
