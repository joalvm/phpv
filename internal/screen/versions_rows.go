package screen

import (
	"strings"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/picker"
	"github.com/joalvm/phpv/internal/versions"
)

// rowMargin is what a row has before its cells: the indentation, the cursor,
// a space, the mark and a space.
const rowMargin = 6

// beside is what the state column keeps beside the bar of a change: the
// percentage, which is at most 100 %, and one column more.
const beside = 7

// columnState is the column of the table that holds the state of a version,
// which is the last of its four: the version, the patch, the support and the
// state.
const columnState = 3

// columnMinimums returns the fewest columns that each column of the table
// takes while the terminal has them, as wide as its words in the two languages
// with a little air.
func columnMinimums() []int {
	return []int{8, 9, 20, 26}
}

// versionHeader returns the cells of the line that names the columns.
func (m Model) versionHeader() []console.Cell {
	names := []string{"version", "patch", "support", "state"}
	cells := make([]console.Cell, len(names))

	for i, name := range names {
		cells[i] = console.Cell{Text: m.text("screen.versions_column_" + name), Tone: console.ToneFaint}
	}

	return cells
}

// versionLayout returns how the columns of the table sit in width columns.
// Every version of the tab counts, so a version that scrolls into sight moves
// no column.
func (m Model) versionLayout(width int) picker.Layout {
	shown := m.versions.shown()
	rows := make([]picker.Row, 0, len(shown))

	for _, version := range shown {
		rows = append(rows, picker.Row{Cells: []console.Cell{
			{Text: version.Minor},
			{Text: version.Patch},
			{Text: m.supportWord(version.Support)},
			{Text: m.stateText(version)},
		}})
	}

	return picker.NewLayout(m.versionHeader(), rows, columnMinimums(), max(width-rowMargin, 0))
}

// supportWord returns how far PHP supports a version, in words.
func (m Model) supportWord(support phpbuild.Support) string {
	switch support {
	case phpbuild.SupportSupported:
		return m.text("screen.versions_support_full")
	case phpbuild.SupportSecurity:
		return m.text("screen.versions_support_security")
	case phpbuild.SupportEOL:
		return m.text("screen.versions_support_none")
	case phpbuild.SupportUnknown:
		return ""
	}

	return ""
}

// supportTone returns the tone of how far PHP supports a version: a warning
// when it is only the security, or none.
func supportTone(support phpbuild.Support) console.Tone {
	if support == phpbuild.SupportSecurity || support == phpbuild.SupportEOL {
		return console.ToneWarning
	}

	return console.TonePlain
}

// stateWord returns the word of the state of v: PROBLEM, ACTIVE, installed,
// or can be installed.
func (m Model) stateWord(v versions.Version) string {
	switch {
	case v.Damaged:
		return m.text(console.Problem().Key())
	case v.Active:
		return m.text(console.Active().Key())
	case v.Installed:
		return m.text("screen.versions_state_installed")
	}

	return m.text("screen.versions_state_available")
}

// stateText returns the state of v with no color, which is the text that the
// column has room for.
func (m Model) stateText(v versions.Version) string {
	text := m.stateWord(v)
	switch {
	case v.Damaged:
		text += ", " + m.text("screen.versions_state_damaged")
	case v.Behind:
		text += ", " + m.text("screen.versions_out", v.Latest)
	}

	return text
}

// stateCell returns the state of v as the table shows it: its word in its own
// tone, and after a comma what a damaged one lacks, or what is out, as a
// warning.
func (m Model) stateCell(v versions.Version) string {
	word := m.stateWord(v)
	if v.Behind || v.Damaged {
		word += ","
	}

	switch {
	case v.Damaged:
		return m.statePaint(console.Problem(), word) + " " + m.paint(console.ToneFaint, m.text("screen.versions_state_damaged"))
	case v.Active:
		word = m.statePaint(console.Active(), word)
	case v.Installed:
		word = m.statePaint(console.Installed(), word)
	default:
		word = m.paint(console.ToneFaint, word)
	}

	if !v.Behind {
		return word
	}

	return word + " " + m.paint(console.ToneWarning, m.text("screen.versions_out", v.Latest))
}

// statePaint returns word in the tone of state when the screen has color.
func (m Model) statePaint(state console.State, word string) string {
	if !m.opts.Color {
		return word
	}

	return state.Paint(word)
}

// versionRow is a row of the table as it shows: its version, its state cell,
// which is the state of the version unless a change of it runs, and whether the
// cursor is on it.
type versionRow struct {
	version  versions.Version
	state    string
	selected bool
}

// versionLine returns the line of row: the cursor, the mark and the cells in
// layout.
func (m Model) versionLine(layout picker.Layout, row versionRow) string {
	v := row.version
	name := console.TonePlain
	cursor := " "

	if row.selected {
		name = console.ToneStrong
		cursor = m.paint(console.ToneAccent, "›")
	}

	mark := m.paint(console.ToneFaint, "○")
	if v.Installed && !v.Damaged {
		mark = m.paint(console.ToneGood, "●")
	}

	cells := []console.Cell{
		{Text: v.Minor, Tone: name},
		{Text: v.Patch},
		{Text: m.supportWord(v.Support), Tone: supportTone(v.Support)},
		{Text: row.state},
	}

	return indentation + cursor + " " + mark + " " + layout.Line(cells, m.paintCell)
}

// paintCell returns a cell of the table with the tone that it has.
func (m Model) paintCell(cell console.Cell) string {
	return m.paint(cell.Tone, cell.Text)
}

// versionHeaderLine returns the line that names the columns of layout.
func (m Model) versionHeaderLine(layout picker.Layout) string {
	return strings.Repeat(" ", rowMargin) + layout.Line(m.versionHeader(), m.paintCell)
}

// changeState returns the state cell of a row of the table that a change runs
// on.
func (m Model) changeState(layout picker.Layout) string {
	return m.changeBar(max(layout.Width(columnState)-beside, 0))
}

// changeBar returns what a row shows while a change runs on it: the bar of width
// cells and its percentage when the change has one row and its download has a
// size, the percentage alone when there is no room for a cell, and the spinner
// when there is nothing to measure.
func (m Model) changeBar(width int) string {
	progress := m.work.progress
	if len(m.work.rows) != 1 || progress.Done || progress.Total <= 0 {
		return m.work.spinner.View()
	}

	cells, percent := console.Bar(width, progress.Received, progress.Total)
	percentage := m.text("console.percentage", percent)

	if width == 0 {
		return percentage
	}

	return m.paintCell(cells[0]) + m.paintCell(cells[1]) + " " + percentage
}
