package matrix

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// position is where the cursor stands in a tab, and which part of the grid
// the tab shows: the first row drawn, and the first version column drawn.
// The cursor's column is 0 for the global layer and 1 and up for each
// version.
type position struct {
	row  int
	col  int
	top  int
	left int

	search search
}

// position returns the position of the current tab.
func (m Model) position() position {
	return m.positions[m.face]
}

// navigate moves the cursor when msg is one of the keys that move it, and
// keeps it on screen.
func (m Model) navigate(msg tea.KeyPressMsg) Model {
	pos := m.positions[m.face]
	data := m.data(m.face)
	name := msg.String()

	pos.row = moveRow(name, pos.row, m.rowRoom(), len(data.visible))
	pos.col = moveColumn(name, pos.col, data.columns())
	m.positions[m.face] = pos

	return m.fit()
}

// place is what the cursor of a tab is on: the name of its row, and the version
// of its column, which is the name of the global layer in the first one.
type place struct {
	row, layer string
}

// places returns what the cursor of each tab is on, which is nothing in a tab
// with no row.
func (m Model) places() [2]place {
	var places [2]place

	for i, pos := range m.positions {
		data := m.data(Face(i))
		if len(data.visible) == 0 {
			continue
		}

		places[i] = place{row: data.row(pos.row).name, layer: globalLayer}
		if pos.col > 0 {
			places[i].layer = data.versions[pos.col-1]
		}
	}

	return places
}

// returned puts the cursor of each tab back on its place, wherever the layers
// that were just read have it. One whose row or version is gone stays where it
// was in the grid.
func (m Model) returned(places [2]place) Model {
	for i, at := range places {
		data := m.data(Face(i))

		for row := range data.visible {
			if data.row(row).name == at.row {
				m.positions[i].row = row
			}
		}

		if col := slices.Index(data.versions, at.layer); col >= 0 {
			m.positions[i].col = col + 1
		}
	}

	return m
}

// moveRow returns the row that the key name leads to from row, among count
// rows, with page rows to a page.
func moveRow(name string, row, page, count int) int {
	switch name {
	case "up":
		row--
	case "down":
		row++
	case "pgup":
		row -= page
	case "pgdown":
		row += page
	case "home":
		row = 0
	case "end":
		row = count - 1
	}

	return within(row, count)
}

// moveColumn returns the column that the key name leads to from col, among
// count columns.
func moveColumn(name string, col, count int) int {
	switch name {
	case "left":
		col--
	case "right":
		col++
	}

	return within(col, count)
}

// within returns i, held between the first and the last of count places.
func within(i, count int) int {
	return max(0, min(i, count-1))
}

// rowRoom is how many rows of the grid fit under its head and above what
// the matrix shows under the grid.
func (m Model) rowRoom() int {
	return max(m.height-1-len(m.tail()), 1)
}

// fit puts the cursor of each tab back inside its grid, and scrolls the
// rows and the version columns just far enough to show it. It runs after
// anything that changes the data, the filter or the size of the terminal.
func (m Model) fit() Model {
	for i := range m.positions {
		data := m.data(Face(i))
		pos := m.positions[i]
		lay := layoutOf(data, m.width, pos.left, m.painter())

		pos.row = within(pos.row, len(data.visible))
		pos.col = within(pos.col, data.columns())
		pos.top = scrolled(pos.top, pos.row, m.rowRoom(), len(data.visible))
		pos.left = scrolled(pos.left, pos.col-1, lay.versions, len(data.versions))
		m.positions[i] = pos
	}

	return m
}

// scrolled returns the first of the size places that a window of total
// places shows, so that cursor is inside it and the window moves as little
// as it can. A cursor below zero, which is not on a place, leaves the
// window where it is.
func scrolled(first, cursor, size, total int) int {
	if cursor >= 0 {
		first = min(max(first, cursor-size+1), cursor)
	}

	return max(min(first, total-size), 0)
}
