package project

import (
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/picker"
)

// phpOptions returns the box of PHP over the rows of choice, on the terminal of
// the user. php is the PHP that the project is compared with, which esc goes on
// with. byItself says that the box opened by itself.
func (c commands) phpOptions(php PHP, choice phpChoice, byItself bool, terminal console.Terminal) picker.Options {
	rows := make([]picker.Row, 0, len(choice.rows))
	for _, row := range choice.rows {
		rows = append(rows, c.phpRow(row))
	}

	return picker.Options{
		Question: c.texts.Text("project.php_box_question"),
		Rows:     rows,
		Widths:   phpWidths(),
		Start:    choice.cursor,
		Bottom:   func(picker.State) string { return c.phpBottom(php.Requires, len(rows)) },
		Enter: func(state picker.State) string {
			row := choice.rows[state.Cursor]

			return c.texts.Text(enterKeyOf(row.state), row.minor)
		},
		Leave:      c.phpLeave(php, byItself),
		Stdin:      terminal.In,
		Stdout:     terminal.Out,
		Color:      terminal.Color,
		Translator: c.texts,
	}
}

// phpRow returns the row of a version in the box of PHP: its name, its patch,
// its note, and what Enter does with it. The active one is already there.
func (c commands) phpRow(row phpRow) picker.Row {
	boxRow := picker.Row{
		Cells: []console.Cell{
			{Text: c.texts.Text("project.php_name", row.minor)},
			{Text: row.patch},
			c.noteCell(row.note),
			c.stateCell(row.state),
		},
		Detail: func(int) string { return c.texts.Text("project.php_box_detail") },
	}

	if row.state == phpActive {
		boxRow.Mark = picker.MarkThere
	}

	return boxRow
}

// noteCell returns the cell of a note, in the warning tone, or an empty one.
func (c commands) noteCell(note string) console.Cell {
	if note == "" {
		return console.Cell{}
	}

	return console.Cell{Text: c.texts.Text("project.php_note_" + note), Tone: console.ToneWarning}
}

// stateCell returns the cell that says what Enter does with a version.
func (c commands) stateCell(state phpState) console.Cell {
	switch state {
	case phpActive:
		return console.Cell{Text: c.texts.Text("console.state_active"), Tone: console.ToneGood}
	case phpInstalled:
		return console.Cell{Text: c.texts.Text("project.php_state_installed"), Tone: console.ToneAccent}
	case phpUpdated:
		return console.Cell{Text: c.texts.Text("project.php_state_updated"), Tone: console.ToneFaint}
	case phpNotInstalled:
	}

	return console.Cell{Text: c.texts.Text("project.php_state_not_installed"), Tone: console.ToneFaint}
}

// enterKeyOf returns the key of the hint of Enter on a version.
func enterKeyOf(state phpState) string {
	switch state {
	case phpActive:
		return "project.php_enter_stay"
	case phpUpdated:
		return "project.php_enter_update"
	case phpNotInstalled:
		return "project.php_enter_install"
	case phpInstalled:
	}

	return "project.php_enter_use"
}

// phpBottom returns the bottom line of the box of PHP: how many versions meet
// what the project asks for, which requires says.
func (c commands) phpBottom(requires string, count int) string {
	asks := requires
	if asks == "" {
		asks = c.texts.Text("project.php_box_what")
	}

	return c.texts.Text(c.texts.Plural("project.php_box_bottom", count), count, asks)
}

// phpLeave returns the hint of esc in the box of PHP: it goes back to the box
// of extensions when the user opened it, goes on with the PHP that the machine
// has when the box opened by itself, and leaves when there is none.
func (c commands) phpLeave(php PHP, byItself bool) string {
	switch {
	case !byItself:
		return c.texts.Text("project.php_leave_back")
	case php.Minor != "":
		return c.texts.Text("project.php_leave_stay", php.Minor)
	default:
		return ""
	}
}
