package project

import (
	"strings"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpini"
)

// The marks of the extensions of a table.
const (
	markPending = "■"
	markActive  = "●"
	markLacking = "!"
)

// finishDryRun prints what a dry run says: the table of the extensions, with
// every pending one marked, and that nothing changed, with what phpv sync
// would turn on. Its document is the one of a run, with nothing written.
func (c commands) finishDryRun(report Report, result phpini.SyncResult, opts options) error {
	if err := c.printTable(report, opts.version); err != nil {
		return err
	}

	if err := c.printNotices(result); err != nil {
		return err
	}

	if err := c.printNothingChanged(console.Names(pendingNames(report.Extensions)), opts.version); err != nil {
		return err
	}

	return c.out.Document(document{Report: report, SyncResult: result})
}

// printNothingChanged prints the INFO of a dry run, with the extensions that
// the same run would turn on. named is the version of --php, which the command
// that the text names needs too.
func (c commands) printNothingChanged(names console.Names, named string) error {
	switch {
	case len(names) == 0:
		return c.out.Info("project.nothing_changed")
	case named == "":
		return c.out.Info("project.nothing_changed_turns_on", names)
	default:
		return c.out.Info("project.nothing_changed_turns_on_version", named, names)
	}
}

// printTable prints the extensions that PHP does not build in, in the order
// of the table, with their state. named is the minor version of --php, which
// names the column of the layer; without it the column is the global one.
func (c commands) printTable(report Report, named string) error {
	rows := report.rows()
	if len(rows) == 0 {
		return nil
	}

	titles := c.columnTitles(named)
	table := [][]console.Cell{{
		{Text: "  " + titles[0]},
		{Text: titles[1]},
		{Text: titles[2]},
		{Text: titles[3]},
	}}

	for _, row := range rows {
		table = append(table, c.tableRow(row, report.PHP.Minor))
	}

	return c.out.Table(table)
}

// columnTitles returns the titles of the columns of the extensions: the
// name, who asks, the layer that the run writes, and what happens on apply.
// named is the minor version of --php, which names the column of the layer;
// without it the column is the global one.
func (c commands) columnTitles(named string) []string {
	layer := c.texts.Text("project.column_global")
	if named != "" {
		layer = named
	}

	return []string{
		c.texts.Text("project.column_extension"),
		c.texts.Text("project.column_asked_for_by"),
		layer,
		c.texts.Text("project.column_on_apply"),
	}
}

// tableRow returns the cells of an extension: its mark and name, who asks for
// it, what its layer says, and what happens when phpv applies.
func (c commands) tableRow(row Extension, minor string) []console.Cell {
	mark, name := markLacking, console.ToneFaint

	switch row.State {
	case Pending:
		mark, name = markPending, console.ToneStrong
	case Active:
		mark = markActive
	case OffInVersion, NotLoaded, Missing, BuiltIn:
	}

	first := console.Cell{Text: c.texts.Text("project.row", mark, row.Name), Tone: name}

	return append([]console.Cell{first}, c.rowCells(row, minor)...)
}

// rowCells returns the cells of an extension that follow its name: who asks
// for it, what its layer says, and what happens when phpv applies.
func (c commands) rowCells(row Extension, minor string) []console.Cell {
	return []console.Cell{
		{Text: c.askers(row.RequiredBy), Tone: console.ToneFaint},
		c.layerCell(row),
		c.applyCell(row, minor),
	}
}

// applyCell returns what happens to an extension when phpv applies.
func (c commands) applyCell(row Extension, minor string) console.Cell {
	switch row.State {
	case Pending:
		return console.Cell{Text: c.texts.Text("project.apply_turns_on"), Tone: console.ToneGood}
	case Active:
		return console.Cell{Text: c.texts.Text("project.apply_active"), Tone: console.ToneFaint}
	case OffInVersion:
		return console.Cell{Text: c.texts.Text("project.apply_off_in", minor), Tone: console.ToneWarning}
	case NotLoaded:
		return console.Cell{Text: c.texts.Text("project.apply_not_loaded"), Tone: console.ToneWarning}
	case Missing:
		return console.Cell{Text: c.texts.Text(missingCell(row.Name)), Tone: console.ToneWarning}
	case BuiltIn:
	}

	return console.Cell{}
}

// missingCell returns the key of what happens to the extension name, which the
// PHP has no DLL for, when phpv applies: where it comes from.
func missingCell(name string) string {
	switch phpbuild.SourceOf(name) {
	case phpbuild.SourcePECL:
		return "project.apply_pecl"
	case phpbuild.SourceNotOnWindows:
		return "project.apply_not_on_windows"
	case phpbuild.SourceUnknown:
	}

	return "project.apply_unknown"
}

// askers returns who asks for an extension: the first, and how many more.
func (c commands) askers(by []string) string {
	if len(by) <= 1 {
		return strings.Join(by, "")
	}

	return c.texts.Text("project.asked_more", by[0], len(by)-1)
}

// layerCell returns what the layer that the run writes says of an extension:
// on, off, or missing for an extension that has no DLL.
func (c commands) layerCell(row Extension) console.Cell {
	switch {
	case row.State == Missing:
		return console.Cell{Text: c.texts.Text("project.layer_missing"), Tone: console.ToneWarning}
	case row.Layer == phpini.ExtensionOn:
		return console.Cell{Text: c.texts.Text("project.layer_on"), Tone: console.ToneGood}
	default:
		return console.Cell{Text: c.texts.Text("project.layer_off"), Tone: console.ToneBad}
	}
}
