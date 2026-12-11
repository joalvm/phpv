package screen

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// The marks of the grid: a changed cell, and the columns that the head says
// are out of sight. The name of a row is followed by nameGap spaces.
const (
	pendingMark = "*"
	hiddenLeft  = "‹"
	hiddenRight = "›"
	nameGap     = 2
)

// cell is one cell of the grid: its word and tone, and whether it holds a
// change that no apply has written.
type cell struct {
	text    string
	tone    tone
	pending bool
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
func (m model) data(t tab) gridData {
	if t == tabSettings {
		return m.settingsData()
	}

	return m.extensionData()
}

// settingsData returns the head of the Settings tab: the directive column,
// the global layer, each version and the value of the active one.
func (m model) settingsData() gridData {
	data := gridData{
		titles:   [2]string{m.text("screen.column_directive"), m.text("screen.column_global")},
		versions: m.settings.Versions,
	}

	if m.settings.EffectiveVersion != nil {
		data.tail = m.text("screen.column_effective", *m.settings.EffectiveVersion)
	}

	return data
}

// painter returns the painter of the screen: with color when the options
// say so.
func (m model) painter() painter {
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

// widths holds the width of each column. The cells of a column are as wide
// as its widest word plus a slot for the bracket on each side and one for
// the mark, over every row, so that a filter or a change moves nothing.
type widths struct {
	name    int
	global  int
	version int
	tail    int
}

// widths returns the width of every column of d.
func (d gridData) widths() widths {
	w := widths{name: lipgloss.Width(d.titles[0]), global: headWidth(d.titles[1])}

	for _, version := range d.versions {
		w.version = max(w.version, headWidth(version))
	}

	w.tail = lipgloss.Width(d.tail)

	for _, row := range d.rows {
		w.name = max(w.name, lipgloss.Width(row.name))
		w.tail = max(w.tail, lipgloss.Width(row.tail.text))

		for i, c := range row.cells {
			if i == 0 {
				w.global = max(w.global, boxWidth(c))
			} else {
				w.version = max(w.version, boxWidth(c))
			}
		}
	}

	return w
}

// boxWidth is the width of a cell: its word, the slot of the mark, and a
// bracket on each side.
func boxWidth(c cell) int {
	return lipgloss.Width(c.text) + 3
}

// headWidth is the width of a title in the head of a column: the title and
// a slot on each side.
func headWidth(title string) int {
	return lipgloss.Width(title) + 2
}

// layout is a grid laid out for a terminal: how wide its columns are and
// which versions it shows.
type layout struct {
	data  gridData
	width widths
	left  int
	shown int
	paint painter
}

// layoutOf lays out d for a terminal width columns wide, with the version
// columns from left on. At least one version stays, though it does not fit.
func layoutOf(d gridData, width, left int, paint painter) layout {
	w := d.widths()
	room := width - 2*margin - w.name - nameGap - w.global

	if d.tail != "" {
		room -= 2 + w.tail
	}

	shown := min(max(room/(w.version+1), 1), len(d.versions))

	return layout{data: d, width: w, left: left, shown: shown, paint: paint}
}

// head returns the line of the titles. A version column that is out of
// sight at the left or at the right shows a hint in the slot beside its
// title.
func (l layout) head() string {
	line := strings.Repeat(" ", margin) + l.padded(l.data.titles[0], l.width.name, toneStrong)
	line += strings.Repeat(" ", nameGap) + l.title(l.data.titles[1], l.width.global, " ", " ")

	for v := l.left; v < l.left+l.shown; v++ {
		lead, trail := " ", " "

		if v == l.left && l.left > 0 {
			lead = hiddenLeft
		}

		if v == l.left+l.shown-1 && v < len(l.data.versions)-1 {
			trail = hiddenRight
		}

		line += " " + l.title(l.data.versions[v], l.width.version, lead, trail)
	}

	if l.data.tail != "" {
		line += "  " + l.padded(l.data.tail, l.width.tail, toneStrong)
	}

	return line
}

// title returns a title between the slots lead and trail, as wide as width.
func (l layout) title(text string, width int, lead, trail string) string {
	return lead + l.padded(text, width-2, toneStrong) + trail
}

// padded returns text in tone, followed by the spaces that make it width
// columns wide.
func (l layout) padded(text string, width int, t tone) string {
	return l.paint.paint(text, t) + strings.Repeat(" ", max(width-lipgloss.Width(text), 0))
}

// line returns the row r with its cursor on the column cursor, or on none
// when cursor is negative.
func (l layout) line(r gridRow, cursor int) string {
	line := strings.Repeat(" ", margin) + l.padded(r.name, l.width.name, toneNone)
	line += strings.Repeat(" ", nameGap) + l.box(r, 0, l.width.global, cursor)

	for v := l.left; v < l.left+l.shown; v++ {
		line += " " + l.box(r, v+1, l.width.version, cursor)
	}

	if l.data.tail != "" {
		line += "  " + l.padded(r.tail.text, l.width.tail, r.tail.tone)
	}

	return line
}

// box returns the cell of column col of r as wide as width: its word in its
// tone, the mark of a pending change, and brackets around both when the
// cursor is on that column.
func (l layout) box(r gridRow, col, width, cursor int) string {
	open, closing := " ", " "
	if col == cursor {
		open, closing = "[", "]"
	}

	c := r.cells[col]
	body := l.paint.paint(c.text, c.tone)
	plain := lipgloss.Width(c.text)

	if c.pending {
		body += l.paint.paint(pendingMark, toneStrong)
		plain += lipgloss.Width(pendingMark)
	}

	return open + body + closing + strings.Repeat(" ", max(width-plain-2, 0))
}
