package matrix

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// Reload returns the command that reads the layers again, for the screen to run
// after something outside the matrix changed the versions or the layers. The
// changes that wait for ctrl+s stay, but the ones of a version that is no longer
// installed, and the ones that the layers already have.
func (m Model) Reload() tea.Cmd {
	return m.load(true)
}

// dropRemoved drops the changes that wait for ctrl+s in the column of a version
// that is no longer there, and what the user types in a cell of it. The global
// layer and the columns of the others keep theirs.
func (m Model) dropRemoved() Model {
	removed := func(layer string) bool {
		return layer != globalLayer && !slices.Contains(m.extensions.Versions, layer)
	}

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

// dropSaved drops the changes that wait for ctrl+s and that the layers already
// have, as a cell that comes back to what its layer says is no change.
func (m Model) dropSaved() Model {
	for _, row := range m.extensions.Extensions {
		for _, layer := range m.layers() {
			key := cellKey{face: Extensions, layer: layer, name: row.Name}
			if change, found := m.pending[key]; found && change.state == layerState(row, layer) {
				delete(m.pending, key)
			}
		}
	}

	for _, row := range m.settings.Settings {
		for _, layer := range m.layers() {
			key := cellKey{face: Settings, layer: layer, name: row.Directive}
			if change, found := m.pending[key]; found && sameValue(change.value, layerValue(row, layer)) {
				delete(m.pending, key)
			}
		}
	}

	return m
}

// layers returns the layers of the columns: the global one and each version.
func (m Model) layers() []string {
	return append([]string{globalLayer}, m.extensions.Versions...)
}
