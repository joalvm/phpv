package project

import (
	"context"
	"errors"
	"slices"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/picker"
)

// plan is what a run turns on, and how its INFO says it.
type plan struct {
	// names are the extensions that the run hands to the sync: everyone that
	// the project asks for, except the ones that the user left unmarked.
	names []string

	// asked says that the user chose them in the box, which already counted
	// them in its bottom line.
	asked bool
}

// boxWidths returns the least width of each column of the box: the name, who
// asks, what the layer says, and what happens on apply. They keep the box of
// every project alike when its texts are short.
func boxWidths() []int {
	return []int{12, 31, 7, 14}
}

// choose says which extensions a run turns on. Where someone can be asked and
// some extension is pending, the user chooses them in the box, and with
// nothing marked, or with esc, the run ends there with an INFO and proceed is
// false. Anywhere else, every extension that the project asks for goes on.
// ctrl+c ends the run with console.ErrIncomplete, which prints nothing.
func (c commands) choose(ctx context.Context, report Report, opts options) (chosen plan, proceed bool, err error) {
	pending := pendingNames(report.Extensions)
	if opts.dryRun || !c.out.Interactive() || len(pending) == 0 {
		return plan{names: allNames(report.Extensions)}, true, nil
	}

	rows := rowsOf(report.Extensions)

	var result picker.Result

	err = c.out.Box(func(terminal console.Terminal) (bool, error) {
		var asked error

		result, asked = picker.ChooseSeveral(ctx, c.boxOptions(rows, report.PHP.Minor, opts, terminal))

		return result.Answer == picker.Chosen, asked
	})
	if errors.Is(err, picker.ErrInterrupted) {
		return plan{}, false, console.ErrIncomplete
	}

	if err != nil {
		return plan{}, false, err
	}

	if result.Answer == picker.Left {
		return plan{}, false, c.out.Info("project.no_changes")
	}

	left := slices.DeleteFunc(slices.Clone(pending), func(name string) bool {
		return slices.ContainsFunc(result.Rows, func(i int) bool { return rows[i].Name == name })
	})

	names := slices.DeleteFunc(allNames(report.Extensions), func(name string) bool { return slices.Contains(left, name) })

	return plan{names: names, asked: true}, true, nil
}

// boxOptions returns the box of extensions that opts asks for, over the rows
// of the table, on the terminal of the user.
func (c commands) boxOptions(rows []Extension, minor string, opts options, terminal console.Terminal) picker.Options {
	titles := c.columnTitles(opts.version)
	header := make([]console.Cell, 0, len(titles))

	for _, title := range titles {
		header = append(header, console.Cell{Text: title, Tone: console.ToneFaint})
	}

	boxRows := make([]picker.Row, 0, len(rows))
	for _, row := range rows {
		boxRows = append(boxRows, c.boxRow(row, minor))
	}

	return picker.Options{
		Question: c.texts.Text("project.box_question"),
		Header:   header,
		Rows:     boxRows,
		Widths:   boxWidths(),
		Bottom: func(state picker.State) string {
			return c.texts.Text(c.texts.Plural("project.box_marked", state.Marked), state.Marked)
		},
		Enter: func(state picker.State) string {
			return c.texts.Text("project.box_enter", state.Marked)
		},
		Stdin:      terminal.In,
		Stdout:     terminal.Out,
		Color:      terminal.Color,
		Translator: c.texts,
	}
}

// boxRow returns the row of an extension: its name and the cells that the
// table has, whether the user can mark it, and the line below the box while
// the cursor is on it.
func (c commands) boxRow(row Extension, minor string) picker.Row {
	boxRow := picker.Row{
		Cells:  append([]console.Cell{{Text: row.Name}}, c.rowCells(row, minor)...),
		Detail: c.detail(row, minor),
	}

	switch row.State {
	case Pending:
		boxRow.Marked = true
		boxRow.Unmarked = console.Cell{Text: c.texts.Text("project.apply_stays"), Tone: console.ToneFaint}
	case Active:
		boxRow.Mark = picker.MarkThere
	case OffInVersion, Missing, BuiltIn:
		boxRow.Mark = picker.MarkWarning
	}

	return boxRow
}
