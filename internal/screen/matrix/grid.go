package matrix

import (
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/console"
)

// The marks of the grid: the row that the cursor is on, a changed cell, and the
// columns that the head says are out of sight.
const (
	rowCursor   = "›"
	pendingMark = "*"
	hiddenLeft  = "‹"
	hiddenRight = "›"
)

// The measures of the grid, in columns. A row starts with the slot of its
// cursor, so its name starts at nameAt, and nothing is drawn in the last column
// of the line. A column wants at least the width that the screens approved give
// it, and never less than its widest word with what follows it: the slot of the
// mark of a changed cell, which is a space and the mark, the hint that more
// versions are out of sight beside a version title, which is a space and its
// mark too, and the cursorSlot that comes before the next column, where the
// cursor stands when it is on that one.
const (
	nameAt      = 4
	rightMargin = 1
	nameGap     = 4
	minName     = 20
	minCell     = 12
	markSlot    = 2
	hintSlot    = 2
	cursorSlot  = 2

	// approvedWidth is how wide the lines of the approved screens are. What a
	// terminal has over it goes to the columns in equal parts.
	approvedWidth = 79

	// readable is how much of a long value its column keeps while there is a
	// version column to take out of sight in its place.
	readable = 14

	// minColumn is what the names and the last column keep in the narrowest
	// terminal.
	minColumn = 6
)

// cell is one cell of the grid: its word and tone, whether it holds a change
// that no apply has written, and the editor that is open over it, or nil.
type cell struct {
	text    string
	tone    console.Tone
	pending bool
	edit    *editor
}

// gridRow is one row: the name, the cell of the global layer first and then
// one for each version, and the value of the active version on Settings.
type gridRow struct {
	name  string
	cells []cell
	tail  cell
}

// gridData is what a tab draws: the titles of its first two columns, its
// versions, the title of the column that stays at the right, which only
// Settings has, and every row. The visible rows are the indexes of the
// rows that the filter lets through.
type gridData struct {
	titles   [2]string
	versions []string
	tail     string
	rows     []gridRow
	visible  []int
}

// data returns what tab t draws.
func (m Model) data(f Face) gridData {
	if f == Settings {
		return m.settingsData()
	}

	return m.extensionData()
}

// painter returns the painter of the screen: with color when the options
// say so.
func (m Model) painter() painter {
	return painter{color: m.opts.Color}
}

// row returns the i-th row that the filter lets through.
func (d gridData) row(i int) gridRow {
	return d.rows[d.visible[i]]
}

// columns returns how many columns the cursor can stand on: the global
// layer and each version.
func (d gridData) columns() int {
	return 1 + len(d.versions)
}

// The rounds in which the columns give back what the terminal does not have. The
// blanks go first. Then a long value goes down to what is readable of it, and a
// name to its last letter, before a version goes out of sight. Only a terminal
// that has no room for one version cuts the rest.
const (
	roundBlanks = iota
	roundReadable
	roundRest
	rounds
)

// column is how wide a column wants to be, and how narrow each round leaves it.
type column struct {
	want   int
	floors [rounds]int
}

// widths holds the columns of a grid. They are as wide as their widest word over
// every row, so that a filter, a change or a cell under edit moves nothing, and
// every version has the same width. The tail has its widest word and no more.
type widths struct {
	name    column
	global  column
	version column
	tail    column
}

// widths returns the width of every column of d.
func (d gridData) widths() widths {
	name := console.Width(d.titles[0])
	tail := console.Width(d.tail)

	var global, version int

	for _, row := range d.rows {
		name = max(name, console.Width(row.name))
		tail = max(tail, console.Width(row.tail.text))

		for i, c := range row.cells {
			if width := console.Width(c.text) + markSlot; i == 0 {
				global = max(global, width)
			} else {
				version = max(version, width)
			}
		}
	}

	title := 0
	for _, version := range d.versions {
		title = max(title, console.Width(version)+hintSlot)
	}

	want := max(minName, name+nameGap)

	return widths{
		name:    column{want: want, floors: [rounds]int{want, name + 1, min(name+1, minColumn)}},
		global:  cellColumn(global, console.Width(d.titles[1])),
		version: cellColumn(version, title),
		tail:    column{want: tail, floors: [rounds]int{tail, min(tail, readable), min(tail, minColumn)}},
	}
}

// cellColumn returns the column of cells whose widest word, with the slot of its
// mark, is widest columns wide, under a title of title columns, which is never cut.
func cellColumn(widest, title int) column {
	whole := max(widest, title) + cursorSlot
	least := title + cursorSlot

	return column{
		want:   max(minCell, whole),
		floors: [rounds]int{whole, max(least, min(whole, readable+markSlot+cursorSlot)), least},
	}
}

// layout is a grid laid out for a terminal: where its columns start and how wide
// they are, the one of the names first, then the global layer, the versions that
// it shows, from left on, and the tail.
type layout struct {
	data     gridData
	starts   []int
	sizes    []int
	versions int
	left     int
	edge     int
	paint    painter
}

// layoutOf lays out d for a terminal width columns wide, with the version
// columns from left on. It shows as many versions as fit once the other columns
// give back what nobody reads, and at least one though it does not fit.
func layoutOf(d gridData, width, left int, paint painter) layout {
	w := d.widths()
	edge := max(width-rightMargin, nameAt)
	room := edge - nameAt

	rest := w.name.floors[roundReadable] + w.global.floors[roundReadable] + w.tail.floors[roundReadable]
	count := min(max((room-rest)/w.version.floors[roundReadable], 1), len(d.versions))

	columns := append([]column{w.name, w.global}, slices.Repeat([]column{w.version}, count)...)
	if d.tail != "" {
		columns = append(columns, w.tail)
	}

	lay := layout{data: d, sizes: sizesOf(columns, room, width-approvedWidth), versions: count, left: left, edge: edge, paint: paint}

	at := nameAt
	for _, size := range lay.sizes {
		lay.starts = append(lay.starts, at)
		at += size
	}

	return lay
}

// sizesOf returns the widths of columns in room columns of a line. When they do
// not fit, the widest one gives back first, a character at a time and the last one
// of those that are as wide, round after round. When there is room left, they
// share in equal parts as much of it as extra says.
func sizesOf(columns []column, room, extra int) []int {
	sizes := make([]int, len(columns))
	over := -room

	for i, c := range columns {
		sizes[i] = c.want
		over += c.want
	}

	for round := range rounds {
		for over > 0 {
			i := widestOver(sizes, columns, round)
			if i < 0 {
				break
			}

			sizes[i]--
			over--
		}
	}

	for i := range max(min(-over, extra), 0) {
		sizes[i%len(sizes)]++
	}

	return sizes
}

// widestOver returns the widest of the columns that can still give back in round,
// the last one when more than one is as wide, or -1 when none can.
func widestOver(sizes []int, columns []column, round int) int {
	widest := -1

	for i, size := range sizes {
		if size > columns[i].floors[round] && (widest < 0 || size >= sizes[widest]) {
			widest = i
		}
	}

	return widest
}

// room returns how many columns the text of column i has: all but the slot of the
// cursor of the next column, which the tail does not have.
func (l layout) room(i int) int {
	if l.data.tail != "" && i == len(l.sizes)-1 {
		return l.sizes[i]
	}

	return l.sizes[i] - cursorSlot
}

// shown returns the cells of r that the grid shows, in the order of its columns.
func (l layout) shown(r gridRow) []cell {
	cells := append([]cell{r.cells[0]}, r.cells[l.left+1:l.left+1+l.versions]...)
	if l.data.tail != "" {
		cells = append(cells, r.tail)
	}

	return cells
}

// head returns the line of the titles. A version column that is out of
// sight at the left or at the right shows a hint beside its title.
func (l layout) head() string {
	titles := append([]string{l.data.titles[1]}, l.data.versions[l.left:l.left+l.versions]...)
	if l.left+l.versions < len(l.data.versions) {
		titles[l.versions] += " " + hiddenRight
	}

	if l.data.tail != "" {
		titles = append(titles, l.data.tail)
	}

	line := strip{paint: l.paint}
	line.put(nameAt, clipped(l.data.titles[0], l.sizes[0]-1), console.ToneFaint)

	for i, title := range titles {
		if i == 1 && l.left > 0 {
			line.put(l.starts[2]-1, hiddenLeft, console.ToneFaint)
		}

		line.put(l.starts[i+1], clipped(title, l.room(i+1)), console.ToneFaint)
	}

	return line.String()
}

// line returns the row r with its cursor on the column cursor, or on none
// when cursor is negative. The cursor is a mark right before the cell that
// space changes: at the start of the row for the global layer, and in the two
// columns before the cell for a version. The name of that row is strong. What
// the user types in a cell goes on over the cells at its right.
func (l layout) line(r gridRow, cursor int) string {
	line := strip{paint: l.paint}
	name := console.TonePlain

	if cursor >= 0 {
		name = console.ToneStrong
	}

	if cursor == 0 {
		line.put(nameAt-cursorSlot, rowCursor, console.ToneAccent)
	}

	line.put(nameAt, clipped(r.name, l.sizes[0]-1), name)

	for i, c := range l.shown(r) {
		at := l.starts[i+1]
		if at <= line.used {
			continue
		}

		if i > 0 && i == cursor-l.left {
			line.put(at-cursorSlot, rowCursor, console.ToneAccent)
		}

		l.draw(&line, i+1, c)
	}

	return line.String()
}

// draw writes c in column i of line: its word in its tone, cut when the column
// has less room, with the mark of a pending change after it, or the text that the
// user types over it, which has the rest of the line.
func (l layout) draw(line *strip, i int, c cell) {
	at := l.starts[i]

	switch {
	case c.edit != nil:
		line.put(at, c.edit.view(l.edge-at), console.ToneStrong)
	case c.pending:
		line.put(at, clipped(c.text, l.room(i)-markSlot), c.tone)
		line.put(line.used+1, pendingMark, console.ToneWarning)
	default:
		line.put(at, clipped(c.text, l.room(i)), c.tone)
	}
}

// strip is a line that is written from left to right: what it holds, and how many
// columns that takes.
type strip struct {
	paint painter
	text  strings.Builder
	used  int
}

// put writes text in tone from the column at on, with blanks up to it.
func (s *strip) put(at int, text string, tone console.Tone) {
	s.text.WriteString(strings.Repeat(" ", max(at-s.used, 0)) + s.paint.paint(text, tone))
	s.used = max(at, s.used) + console.Width(text)
}

// String returns the line.
func (s *strip) String() string { return s.text.String() }
