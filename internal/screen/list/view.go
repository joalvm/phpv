package list

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/picker"
)

const (
	// indentation is the space at the left of every line of the screen.
	indentation = "  "

	// columnSpace separates two things of one line.
	columnSpace = "  "

	// titleIndent is what a title of a section has before it.
	titleIndent = "    "

	// rowMargin is what a row has before its cells: the indentation, the cursor,
	// a space, the mark and a space.
	rowMargin = 6

	// markColumns is what of it goes in a list with no marks.
	markColumns = 2

	// mostTextLines is how many lines the text of a row takes at most.
	mostTextLines = 2
)

// View returns the lines of the list: the search, the names of the columns, the
// titles and the rows in sight, and the text of the row of the cursor. They are
// as many as its height at most, and one more for the second line of a text.
func (l List) View() []string {
	if l.height <= 0 {
		return nil
	}

	items := l.items()
	shares := l.split(len(items))
	layout := l.layout()

	var lines []string

	if shares.search {
		lines = append(lines, l.searchLine())
	}

	if shares.header {
		lines = append(lines, strings.Repeat(" ", l.margin())+layout.Line(l.header(), l.paintCell))
	}

	lines = slices.Concat(lines, l.body(items, shares.window, layout), l.textBelow(shares.text))

	for i, line := range lines {
		lines[i] = ansi.Truncate(strings.TrimRight(line, " "), max(l.width, 0), ellipsis)
	}

	// textRows leaves the second line of a text out of the height.
	return lines[:min(len(lines), l.height+min(shares.text, 1))]
}

// body returns the titles and rows of the window, or that nothing matches the
// search.
func (l List) body(items []item, window int, layout picker.Layout) []string {
	if !l.opts.Delivers && l.query() != "" && len(l.found()) == 0 {
		text := l.say("screen.list_no_match", l.query())

		return []string{strings.Repeat(" ", rowMargin) + l.paint(console.ToneFaint, text)}
	}

	current, _ := l.Current()
	if l.blurred {
		current = Row{}
	}

	lines := make([]string, 0, window)

	for _, it := range items[l.top:min(l.top+window, len(items))] {
		if it.title != "" {
			lines = append(lines, titleIndent+l.paint(console.ToneStrong, it.title))

			continue
		}

		row := l.content.Rows[it.row]

		if row.Empty != "" {
			lines = append(lines, strings.Repeat(" ", l.margin())+l.paint(console.ToneFaint, row.Empty))

			continue
		}

		lines = append(lines, l.rowLine(layout, row, current.ID))
	}

	return lines
}

// rowLine returns the line of row: the cursor when its ID is current, the mark
// and the cells in layout, with the first one strong under the cursor.
func (l List) rowLine(layout picker.Layout, row Row, current string) string {
	cursor, cells := " ", row.Cells

	if row.ID == current {
		cursor = l.paint(console.ToneAccent, "›")
		cells = slices.Clone(cells)

		if len(cells) > 0 {
			cells[0].Tone = console.ToneStrong
		}
	}

	mark := " "
	if row.Mark.Text != "" {
		mark = l.paintCell(row.Mark)
	}

	before := indentation + cursor + " "
	if !l.opts.Unmarked {
		before += mark + " "
	}

	return before + layout.Line(cells, l.paintCell)
}

// margin returns how many columns a row has before its cells.
func (l List) margin() int {
	if l.opts.Unmarked {
		return rowMargin - markColumns
	}

	return rowMargin
}

// header returns the cells of the line that names the columns.
func (l List) header() []console.Cell {
	cells := make([]console.Cell, len(l.content.Header))

	for i, name := range l.content.Header {
		cells[i] = console.Cell{Text: name, Tone: console.ToneFaint}
	}

	return cells
}

// layout returns how the columns sit in the width of the list. Every row
// counts, so neither the search nor the scrolling moves a column.
func (l List) layout() picker.Layout {
	rows := make([]picker.Row, 0, len(l.content.Rows))

	for _, row := range l.content.Rows {
		rows = append(rows, picker.Row{Cells: row.Cells})
	}

	header, minimums, area := l.header(), l.content.Minimums, max(l.width-l.margin(), 0)

	if l.content.Yield > 0 {
		rows, minimums = yielded(header, rows, minimums, l.content.Yield, area)
	}

	return picker.NewLayout(header, rows, minimums, area)
}

// yielded returns rows and minimums with the column yield cut by what the
// columns miss to fit in area, down to the width of its name. The other
// columns then share what is still missing, as in any table.
func yielded(header []console.Cell, rows []picker.Row, minimums []int, yield, area int) ([]picker.Row, []int) {
	widths := cellWidths(header, rows)
	if yield >= len(widths) {
		return rows, minimums
	}

	missing := len(columnSpace)*(len(widths)-1) - area
	for _, width := range widths {
		missing += width
	}

	if missing <= 0 {
		return rows, minimums
	}

	room := max(console.Width(header[yield].Text), widths[yield]-missing)

	for i, row := range rows {
		if yield < len(row.Cells) {
			rows[i].Cells = slices.Clone(row.Cells)
			rows[i].Cells[yield].Text = ansi.Truncate(row.Cells[yield].Text, room, ellipsis)
		}
	}

	if yield < len(minimums) {
		minimums = slices.Clone(minimums)
		minimums[yield] = min(minimums[yield], room)
	}

	return rows, minimums
}

// cellWidths returns the width of the widest cell of each column of header,
// its name included.
func cellWidths(header []console.Cell, rows []picker.Row) []int {
	widths := make([]int, len(header))

	for i, cell := range header {
		widths[i] = console.Width(cell.Text)
	}

	for _, row := range rows {
		for i, cell := range row.Cells[:min(len(row.Cells), len(widths))] {
			widths[i] = max(widths[i], console.Width(cell.Text))
		}
	}

	return widths
}

// textBelow returns the empty line and the text of the row of the cursor, or
// nothing when the list keeps no line for it or the row has none.
func (l List) textBelow(kept int) []string {
	text := l.rowText()
	if kept == 0 || len(text) == 0 {
		return nil
	}

	lines := []string{""}
	for _, line := range text {
		lines = append(lines, indentation+l.paint(console.ToneFaint, line))
	}

	return lines
}

// rowText returns the text of the row of the cursor in its lines.
func (l List) rowText() []string {
	row, onRow := l.Current()
	if !onRow {
		return nil
	}

	return l.wrapped(row.Text)
}

// longestText returns how many lines the longest text of the rows that show
// takes.
func (l List) longestText() int {
	longest := 0

	for _, i := range l.found() {
		longest = max(longest, len(l.wrapped(l.content.Rows[i].Text)))
	}

	return longest
}

// wrapped returns text in the lines that the list gives it: broken between its
// words, and two at most, the second cut with … when the text goes on.
func (l List) wrapped(text string) []string {
	room := max(l.width-len(indentation), 1)

	var lines []string

	for paragraph := range strings.SplitSeq(text, "\n") {
		lines = append(lines, filled(strings.Fields(paragraph), room)...)
	}

	if len(lines) <= mostTextLines {
		return lines
	}

	rest := strings.Join(lines[mostTextLines-1:], " ")

	return append(lines[:mostTextLines-1], ansi.Truncate(rest, room, ellipsis))
}

// filled returns words in lines of at most room columns. A word wider than
// room is cut in pieces, so no part of it is lost. A date keeps its hyphens
// together, which the wrapping of ansi would break.
func filled(words []string, room int) []string {
	var lines []string

	line := ""

	for _, word := range words {
		switch {
		case line == "":
			line = word
		case console.Width(line)+1+console.Width(word) <= room:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}

	if line != "" {
		lines = append(lines, line)
	}

	var fitted []string

	for _, whole := range lines {
		fitted = append(fitted, strings.Split(ansi.Hardwrap(whole, room, false), "\n")...)
	}

	return fitted
}

// say returns the text of key with args.
func (l List) say(key string, args ...any) string {
	return l.opts.Translator.Text(key, args...)
}

// paint returns text in tone, or as it is when the list has no color.
func (l List) paint(tone console.Tone, text string) string {
	if !l.opts.Color {
		return text
	}

	return console.Paint(tone, text)
}

// paintCell returns a cell of a row with the tone that it has.
func (l List) paintCell(cell console.Cell) string {
	return l.paint(cell.Tone, cell.Text)
}
