// Package list is the list that the tabs of the full screen share: rows in
// sections under the names of their columns, a cursor, the scrolling that keeps
// it in sight, a search, and under them the text of the row of the cursor. It
// keeps no data of its own: a tab gives it its rows again when they change, and
// the cursor follows its row.
package list

import (
	"slices"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// fewestLines is how many lines of the list the text of a row leaves at least:
// the row of the cursor, and one above and one below it. In a window too low for
// both, the text goes.
const fewestLines = 3

// Row is one row of a list, or the text of a section that has none.
type Row struct {
	// ID is unique in the list: the cursor follows it when the rows change.
	ID string

	// Section is the title of the section of the row, or empty. The rows of one
	// section come together.
	Section string

	// Name is what the search compares.
	Name string

	// Mark is the symbol before the cells, in its tone.
	Mark console.Cell

	// Cells are the columns of the row, each with its tone. The first one names
	// the row, so it is strong while the cursor is on it. A cell of a plain tone
	// may hold color of its own, like the bar of a download.
	Cells []console.Cell

	// Text is shown faint under the list while the cursor is on the row. A line
	// break starts a line of it.
	Text string

	// Empty, when it is not empty, makes this what Section shows, faint, for
	// having no row. Only Section counts beside it, and the cursor is never on
	// it.
	Empty string
}

// Content is what a tab lists.
type Content struct {
	// Header names the columns.
	Header []string

	// Minimums are the fewest columns that each one takes while the list has
	// them.
	Minimums []int

	// Yield is the column that gives back first when the columns do not fit:
	// it is cut with … down to the width of its name before any other loses
	// what its cells need. 0, the column of the names, is none.
	Yield int

	// Rows show in the order in which they come.
	Rows []Row

	// Total is what the right of the search line says while nothing is
	// searched, like 65 extensions.
	Total string
}

// Options is how a list draws.
type Options struct {
	Translator *i18n.Translator

	// Color paints the tones.
	Color bool

	// Search puts the line of the search over the list, which / starts.
	Search bool

	// Delivers makes that line one that only keeps its text, for a tab that
	// asks for the rows elsewhere: the user types from the start, no row is
	// filtered, the arrows move the cursor, every other key is text, and Total
	// stays at the right of the line.
	Delivers bool

	// Unmarked drops the mark of the rows, whose cells start where it would be.
	Unmarked bool

	// Dimmed draws a search that is kept as a quiet line: its text without a
	// tone, and the rest of it faint.
	Dimmed bool
}

// List is a list of a tab. It is a value: each method that changes it returns
// the new one, as a model of Bubble Tea does.
type List struct {
	opts    Options
	content Content

	// input holds what the user searches, and typing is whether they still type
	// it.
	input  textinput.Model
	typing bool

	// width and height are the room of the list, and quiet hides the text of the
	// row.
	width, height int
	quiet         bool

	// blurred hides the cursor, while another thing takes the keys.
	blurred bool

	// cursor is the place of the cursor among the rows that show, and top the
	// first of the lines of the window.
	cursor, top int
}

// item is a line that scrolls: the title of a section, or else the row at index
// row of the content.
type item struct {
	title string
	row   int
}

// split is how the lines of a list are shared.
type split struct {
	search, header bool

	// window is how many lines of titles and rows show, and text how many lines
	// of text are kept under them.
	window, text int
}

// New returns a list with no rows.
func New(opts Options) List {
	l := List{opts: opts, input: newInput()}
	if opts.Delivers {
		return l.open()
	}

	return l
}

// Blur returns the list without its cursor when blurred says so, while another
// thing takes the keys.
func (l List) Blur(blurred bool) List {
	l.blurred = blurred

	return l
}

// Query returns the text of the search.
func (l List) Query() string {
	return l.query()
}

// SetContent returns the list with content. The cursor stays on its row, by its
// ID, or else on the one that takes its place, or on the last one.
func (l List) SetContent(content Content) List {
	before, had := l.Current()
	l.content = content

	if had {
		at := slices.IndexFunc(l.found(), func(i int) bool { return content.Rows[i].ID == before.ID })
		if at >= 0 {
			return l.moveTo(at)
		}
	}

	return l.moveTo(l.cursor)
}

// Select returns the list with the cursor on the row id. A search that leaves
// that row out is dropped.
func (l List) Select(id string) List {
	ofRow := func(i int) bool { return l.content.Rows[i].ID == id }

	at := slices.IndexFunc(l.found(), ofRow)
	if at < 0 {
		l = l.keep()
		l.input.Reset()

		at = slices.IndexFunc(l.found(), ofRow)
	}

	if at < 0 {
		return l.scrolled()
	}

	return l.moveTo(at)
}

// Resize returns the list in width columns and height lines.
func (l List) Resize(width, height int) List {
	l.width, l.height = width, height

	return l.scrolled()
}

// HideText returns the list without the text of its row when hidden says so,
// for a message that takes its place.
func (l List) HideText(hidden bool) List {
	l.quiet = hidden

	return l.scrolled()
}

// Current returns the row of the cursor, and false when no row shows.
func (l List) Current() (Row, bool) {
	found := l.found()
	if l.cursor < 0 || l.cursor >= len(found) {
		return Row{}, false
	}

	return l.content.Rows[found[l.cursor]], true
}

// ColumnWidth returns how many columns column i takes, for a cell that draws to
// its room, like a bar.
func (l List) ColumnWidth(i int) int {
	return l.layout().Width(i)
}

// Press applies a key, and reports whether it was one of the list: the ones
// that move the cursor, the ones of the search, and every key while the user
// types it.
func (l List) Press(msg tea.KeyPressMsg) (List, bool) {
	if step, moves := l.step(msg.String()); moves {
		return l.moveTo(l.cursor + step), true
	}

	return l.pressSearch(msg)
}

// step returns how many rows the key called name moves the cursor.
func (l List) step(name string) (int, bool) {
	if l.opts.Delivers && name != "up" && name != "down" {
		return 0, false
	}

	page := max(l.split(len(l.items())).window-1, 1)
	all := len(l.content.Rows)

	switch name {
	case "up":
		return -1, true
	case "down":
		return 1, true
	case "pgup":
		return -page, true
	case "pgdown":
		return page, true
	case "home":
		return -all, true
	case "end":
		return all, true
	}

	return 0, false
}

// moveTo returns the list with the cursor on the row at place at among the ones
// that show, or on the nearest one.
func (l List) moveTo(at int) List {
	l.cursor = max(min(at, len(l.found())-1), 0)

	return l.scrolled()
}

// found returns the indexes of the rows of the content that the cursor can be
// on: those that the search matches.
func (l List) found() []int {
	var found []int

	for i, row := range l.content.Rows {
		if row.Empty == "" && l.matches(row.Name) {
			found = append(found, i)
		}
	}

	return found
}

// items returns the lines that scroll: each title before the first row of its
// section, and the rows. While the user searches, a section with no row that
// matches is not there.
func (l List) items() []item {
	var items []item

	section := ""

	for i, row := range l.content.Rows {
		if !l.shows(row) {
			continue
		}

		if row.Section != "" && row.Section != section {
			items = append(items, item{title: row.Section})
		}

		section = row.Section
		items = append(items, item{row: i})
	}

	return items
}

// shows reports whether row is a line of the list now.
func (l List) shows(row Row) bool {
	if row.Empty != "" {
		return l.query() == ""
	}

	return l.matches(row.Name)
}

// scrolled returns the list with its window just where the cursor is in sight.
func (l List) scrolled() List {
	items, found := l.items(), l.found()
	window := l.split(len(items)).window
	last := max(len(items)-window, 0)

	if l.cursor >= len(found) {
		l.top = min(max(l.top, 0), last)

		return l
	}

	line := slices.IndexFunc(items, func(it item) bool { return it.title == "" && it.row == found[l.cursor] })
	l.top = min(l.top, line)

	// What is before the first row and after the last one has no row to reach
	// it with, so it shows with them.
	switch {
	case l.cursor == 0:
		l.top = 0
	case l.cursor == len(found)-1:
		l.top = max(l.top, min(line, last))
	}

	if l.top == line && line > 0 && window > 1 && items[line-1].title != "" {
		l.top--
	}

	l.top = min(max(l.top, line-window+1, 0), last)

	return l
}

// split shares the lines of the list, for lines of titles and rows. The line of
// the search and the names of the columns go only when the list would have no
// line left for its row.
func (l List) split(lines int) split {
	var s split

	room := l.height

	if l.opts.Search && room > 1 {
		s.search = true
		room--
	}

	if len(l.content.Header) > 0 && room > 1 {
		s.header = true
		room--
	}

	s.text = l.textRows(lines, room)
	if s.text > 0 {
		room -= s.text + 1
	}

	s.window = max(room, 1)

	return s
}

// textRows returns how many lines the list keeps for the text of its row, in
// room lines that lines of titles and rows share with it and the empty line
// before it. When the rows all fit, it is what the text of the row takes.
// Otherwise it is one line, so no row moves with the cursor: the second line of
// a text goes under the list, in the empty line that the frame has there.
func (l List) textRows(lines, room int) int {
	longest := l.longestText()
	if l.quiet || longest == 0 {
		return 0
	}

	kept := 1
	if lines+1+longest <= room {
		kept = len(l.rowText())
	}

	if kept > 0 && room-kept-1 < min(lines, fewestLines) {
		return 0
	}

	return kept
}
