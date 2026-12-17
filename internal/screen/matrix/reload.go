package matrix

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// Reload returns the command that reads the layers again, for the screen to run
// after something outside the matrix changed the versions. The changes that
// wait for ctrl+s stay, but the ones of a version that is no longer installed,
// which a removal took away.
func (m Model) Reload() tea.Cmd {
	return m.load(true)
}

// dropRemoved drops the changes that wait for ctrl+s in the column of a version
// that is not one of installed, and what the user types in a cell of it. The
// global layer and the columns of the others keep theirs.
func (m Model) dropRemoved(installed []string) Model {
	removed := func(layer string) bool { return layer != globalLayer && !slices.Contains(installed, layer) }

	for key := range m.pending {
		if removed(key.layer) {
			delete(m.pending, key)
		}
	}

	if m.edit.open && removed(m.edit.key.layer) {
		m.edit = m.edit.end()
	}

	return m
}
