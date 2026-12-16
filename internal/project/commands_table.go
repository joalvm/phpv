package project

import (
	"strings"

	"github.com/joalvm/phpv/internal/console"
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

	pending := pendingNames(report.Extensions)

	if len(pending) == 0 {
		if err := c.out.Info("project.nothing_changed"); err != nil {
			return err
		}
	} else if err := c.out.Info("project.nothing_changed_turns_on", console.List(pending)); err != nil {
		return err
	}

	return c.out.Document(document{Report: report, SyncResult: result})
}

// printTable prints the extensions that PHP does not build in, in the order
// of the table, with their state. named is the minor version of --php, which
// names the column of the layer; without it the column is the global one.
func (c commands) printTable(report Report, named string) error {
	rows := rowsOf(report.Extensions)
	if len(rows) == 0 {
		return nil
	}

	layer := c.texts.Text("project.column_global")
	if named != "" {
		layer = named
	}

	table := [][]console.Cell{{
		{Text: "  " + c.texts.Text("project.column_extension")},
		{Text: c.texts.Text("project.column_asked_for_by")},
		{Text: layer},
		{Text: c.texts.Text("project.column_on_apply")},
	}}

	for _, row := range rows {
		table = append(table, c.tableRow(row, report.PHP.Minor))
	}

	return c.out.Table(table)
}

// tableRow returns the cells of an extension: its mark and name, who asks for
// it, what its layer says, and what happens when phpv applies.
func (c commands) tableRow(row Extension, minor string) []console.Cell {
	mark, name, apply := markLacking, console.ToneFaint, console.Cell{}

	switch row.State {
	case Pending:
		mark, name, apply = markPending, console.ToneStrong, console.Cell{Text: c.texts.Text("project.apply_turns_on"), Tone: console.ToneGood}
	case Active:
		mark, apply = markActive, console.Cell{Text: c.texts.Text("project.apply_active"), Tone: console.ToneFaint}
	case OffInVersion:
		apply = console.Cell{Text: c.texts.Text("project.apply_off_in", minor), Tone: console.ToneWarning}
	case Missing:
		apply = console.Cell{Text: c.texts.Text("project.apply_pecl"), Tone: console.ToneWarning}
	case BuiltIn:
	}

	return []console.Cell{
		{Text: c.texts.Text("project.row", mark, row.Name), Tone: name},
		{Text: c.askers(row.RequiredBy), Tone: console.ToneFaint},
		c.layerCell(row),
		apply,
	}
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
