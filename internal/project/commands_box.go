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
// The key of the box that changes the PHP opens the box of PHP, and the box of
// extensions comes back after it: as the user left it when the PHP stayed, and
// for the new PHP when it changed. ctrl+c ends the run with
// console.ErrIncomplete, which prints nothing.
func (c commands) choose(ctx context.Context, sess *session) (chosen plan, proceed bool, err error) {
	var left *picker.Result

	for {
		if !c.asksExtensions(sess) {
			return plan{names: allNames(sess.report.Extensions)}, true, nil
		}

		result, asked := c.askExtensions(ctx, sess, left)
		if asked != nil {
			return plan{}, false, asked
		}

		switch result.Answer {
		case picker.Left:
			return plan{}, false, c.out.Info(leftKeyOf(sess))
		case picker.Chosen:
			return chosenPlan(sess.report, result), true, nil
		case picker.Key:
		}

		changed, settled := c.settlePHP(ctx, sess, false)
		if settled != nil {
			return plan{}, false, settled
		}

		left = nil
		if !changed {
			left = &result
		}
	}
}

// leftKeyOf returns the key of the INFO of a run that ends with no extension
// turned on: that nothing changed, unless the run changed the PHP before.
func leftKeyOf(sess *session) string {
	if sess.changed {
		return "project.none_turned_on"
	}

	return "project.no_changes"
}

// asksExtensions reports whether the user chooses the extensions in a box:
// someone can be asked, the run writes, and some extension is pending.
func (c commands) asksExtensions(sess *session) bool {
	return !sess.opts.dryRun && c.out.Interactive() && len(pendingNames(sess.report.Extensions)) > 0
}

// askExtensions opens the box of extensions of the project, with the cursor
// and the marks where left says the user had them, when it is not nil, and
// returns what the user did. ctrl+c is console.ErrIncomplete.
func (c commands) askExtensions(ctx context.Context, sess *session, left *picker.Result) (picker.Result, error) {
	var result picker.Result

	err := c.out.Box(func(terminal console.Terminal) (bool, error) {
		var asked error

		result, asked = picker.ChooseSeveral(ctx, c.boxOptions(sess, left, terminal))

		return result.Answer == picker.Chosen, asked
	})
	if errors.Is(err, picker.ErrInterrupted) {
		return result, console.ErrIncomplete
	}

	return result, err
}

// chosenPlan returns what the run turns on after the user chose in the box:
// everything that the project asks for, except the pending extensions that
// the user left unmarked.
func chosenPlan(report Report, result picker.Result) plan {
	rows := rowsOf(report.Extensions)

	left := slices.DeleteFunc(pendingNames(report.Extensions), func(name string) bool {
		return slices.ContainsFunc(result.Rows, func(i int) bool { return rows[i].Name == name })
	})

	names := slices.DeleteFunc(allNames(report.Extensions), func(name string) bool { return slices.Contains(left, name) })

	return plan{names: names, asked: true}
}

// boxOptions returns the box of extensions of the project, over the rows of the
// table, on the terminal of the user. The cursor and the marks are the ones
// that left says, when it is not nil. A run that was not told which PHP to use
// has the key that changes it.
func (c commands) boxOptions(sess *session, left *picker.Result, terminal console.Terminal) picker.Options {
	titles := c.columnTitles(sess.opts.version)
	header := make([]console.Cell, 0, len(titles))

	for _, title := range titles {
		header = append(header, console.Cell{Text: title, Tone: console.ToneFaint})
	}

	rows := rowsOf(sess.report.Extensions)
	boxRows := make([]picker.Row, 0, len(rows))

	for _, row := range rows {
		boxRows = append(boxRows, c.boxRow(row, sess.report.PHP.Minor))
	}

	opts := picker.Options{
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

	if sess.opts.version == "" {
		opts.ExtraKey, opts.ExtraHint = "v", c.texts.Text("project.box_change_php")
	}

	if left != nil {
		opts.Start = left.Cursor

		for i := range opts.Rows {
			opts.Rows[i].Marked = opts.Rows[i].Marked && slices.Contains(left.Rows, i)
		}
	}

	return opts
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
