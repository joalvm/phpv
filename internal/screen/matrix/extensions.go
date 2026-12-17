package matrix

import (
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
)

// globalLayer names the global layer in a cellKey, where a version layer
// has its minor version.
const globalLayer = "global"

// pendingCell is a change that no apply has written: the state that an
// extension cell says once it is applied, or the value that a setting cell
// has, which is nil when it inherits.
type pendingCell struct {
	state phpini.ExtensionState
	value *string
}

// extensionData returns the Extensions tab: every extension in the order
// of the matrix, with the cell of the global layer and one for each
// version, and the ones that the filter lets through.
func (m Model) extensionData() gridData {
	data := gridData{
		titles:   [2]string{m.text("screen.column_extension"), m.text("screen.column_global")},
		versions: m.extensions.Versions,
	}

	filter := m.positions[Extensions].search

	for i, row := range m.extensions.Extensions {
		data.rows = append(data.rows, m.extensionRow(row, data.versions))

		if filter.matches(row.Name) {
			data.visible = append(data.visible, i)
		}
	}

	return data
}

// extensionRow returns the row of an extension.
func (m Model) extensionRow(row phpini.ExtensionRow, versions []string) gridRow {
	cells := make([]cell, 0, 1+len(versions))
	cells = append(cells, m.extensionCell(row, globalLayer))

	for _, version := range versions {
		cells = append(cells, m.extensionCell(row, version))
	}

	return gridRow{name: row.Name, cells: cells}
}

// extensionCell returns the cell of an extension in layer, as phpv ext list
// shows it: what the layer says, and missing when the version has no DLL
// and its layer does not turn the extension off. A change that no apply
// has written shows its new state, with the mark.
func (m Model) extensionCell(row phpini.ExtensionRow, layer string) cell {
	state := m.shownState(row, layer)
	_, pending := m.pending[cellKey{face: Extensions, layer: layer, name: row.Name}]

	c := m.stateCell(state)
	if lacksDLL(row, layer) && state != phpini.ExtensionOff {
		c = cell{text: m.text("phpini.cell_missing"), tone: console.ToneWarning}
	}

	c.pending = pending

	return c
}

// stateCell returns the cell of a layer that says state.
func (m Model) stateCell(state phpini.ExtensionState) cell {
	switch state {
	case phpini.ExtensionOn:
		return cell{text: m.text("phpini.cell_on"), tone: console.ToneGood}
	case phpini.ExtensionOff:
		return cell{text: m.text("phpini.cell_off"), tone: console.ToneBad}
	case phpini.ExtensionInherit:
	}

	return cell{text: m.text("phpini.cell_inherit"), tone: console.ToneFaint}
}

// lacksDLL reports whether layer is a version whose build has no DLL of the
// extension.
func lacksDLL(row phpini.ExtensionRow, layer string) bool {
	return layer != globalLayer && row.Effective[layer] == phpini.EffectiveMissing
}

// layerState returns what the layer says of the extension in the layers
// that were read.
func layerState(row phpini.ExtensionRow, layer string) phpini.ExtensionState {
	if layer == globalLayer {
		return row.Global
	}

	return row.Layers[layer]
}

// shownState returns what the layer says once the pending changes apply.
func (m Model) shownState(row phpini.ExtensionRow, layer string) phpini.ExtensionState {
	if change, found := m.pending[cellKey{face: Extensions, layer: layer, name: row.Name}]; found {
		return change.state
	}

	return layerState(row, layer)
}

// nextState returns the state that space gives a cell: on, off, inherit and
// on again.
func nextState(state phpini.ExtensionState) phpini.ExtensionState {
	switch state {
	case phpini.ExtensionOn:
		return phpini.ExtensionOff
	case phpini.ExtensionOff:
		return phpini.ExtensionInherit
	case phpini.ExtensionInherit:
	}

	return phpini.ExtensionOn
}

// nextStateWithoutDLL returns the state that space gives a cell of a build
// that has no DLL to turn on: off, inherit and off again.
func nextStateWithoutDLL(state phpini.ExtensionState) phpini.ExtensionState {
	if state == phpini.ExtensionOff {
		return phpini.ExtensionInherit
	}

	return phpini.ExtensionOff
}

// cycle gives the cell under the cursor its next state. A cell that comes
// back to what its layer says is no change any more.
func (m Model) cycle() Model {
	data := m.extensionData()
	pos := m.positions[Extensions]

	if m.face != Extensions || len(data.visible) == 0 {
		return m
	}

	row := m.extensions.Extensions[data.visible[pos.row]]

	layer := globalLayer
	if pos.col > 0 {
		layer = data.versions[pos.col-1]
	}

	key := cellKey{face: Extensions, layer: layer, name: row.Name}

	step := nextState
	if lacksDLL(row, layer) {
		step = nextStateWithoutDLL
	}

	next := step(m.shownState(row, layer))

	if next == layerState(row, layer) {
		delete(m.pending, key)
	} else {
		m.pending[key] = pendingCell{state: next}
	}

	return m
}
