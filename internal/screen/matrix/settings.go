package matrix

import (
	"cmp"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
)

// emptyValue is how a cell shows a value that is the empty string, so that
// it differs from a cell that inherits.
const emptyValue = `""`

// settingsData returns the Settings tab: the directives that a layer sets,
// or that a pending change touches, and, while the filter has a text, the
// ones of the matrix that hold it; with the cell of the global layer, one
// for each version, and the value of the active version at the right. The
// filter lets through the rows whose name holds its text.
func (m Model) settingsData() gridData {
	data := gridData{
		titles:   [2]string{m.text("screen.column_directive"), m.text("screen.column_global")},
		versions: m.settings.Versions,
	}

	if m.settings.EffectiveVersion != nil {
		data.tail = m.text("screen.column_effective", *m.settings.EffectiveVersion)
	}

	filter := m.positions[Settings].search

	for i, row := range m.candidates() {
		data.rows = append(data.rows, m.settingRow(row, data.versions))

		if filter.matches(row.Directive) {
			data.visible = append(data.visible, i)
		}
	}

	return data
}

// inOrder returns the matrix with its rows in the order that the files of the
// layers write them: the ones of the global layer first and then what each
// version adds, as the Order of each says, and by name where that is the same.
func inOrder(matrix phpini.SettingMatrix) phpini.SettingMatrix {
	matrix.Settings = slices.SortedStableFunc(slices.Values(matrix.Settings), func(a, b phpini.SettingRow) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), strings.Compare(a.Directive, b.Directive))
	})

	return matrix
}

// candidates returns the rows of the matrix that the tab draws, in the order of
// inOrder. A row that no layer sets and no change touches is one only while the
// filter has a text that its name holds.
func (m Model) candidates() []phpini.SettingRow {
	filter := m.positions[Settings].search

	var rows []phpini.SettingRow

	for _, row := range m.settings.Settings {
		if m.isSet(row) || (filter.text() != "" && filter.matches(row.Directive)) {
			rows = append(rows, row)
		}
	}

	return rows
}

// isSet reports whether a layer sets the directive of row, or a pending
// change touches it.
func (m Model) isSet(row phpini.SettingRow) bool {
	if row.Global != nil {
		return true
	}

	for _, value := range row.Layers {
		if value != nil {
			return true
		}
	}

	for key := range m.pending {
		if key.face == Settings && key.name == row.Directive {
			return true
		}
	}

	return false
}

// settingRow returns the row of a directive.
func (m Model) settingRow(row phpini.SettingRow, versions []string) gridRow {
	cells := make([]cell, 0, 1+len(versions))
	cells = append(cells, m.settingCell(row, globalLayer))

	for _, version := range versions {
		cells = append(cells, m.settingCell(row, version))
	}

	tail := m.valueCell(row.Effective)
	if row.Effective != nil {
		tail.tone = console.ToneStrong
	}

	return gridRow{name: row.Directive, cells: cells, tail: tail}
}

// settingCell returns the cell of a directive in layer: its value, or a dot
// when the layer leaves it to the layers below. A change that no apply has
// written shows its new value, with the mark, and the cell under edit shows
// the text being typed, with the caret, and keeps the width of its value.
func (m Model) settingCell(row phpini.SettingRow, layer string) cell {
	key := cellKey{face: Settings, layer: layer, name: row.Directive}
	c := m.valueCell(m.shownValue(row, layer))

	if m.edit.open && m.edit.key == key {
		c.edit = &m.edit

		return c
	}

	_, c.pending = m.pending[key]

	return c
}

// valueCell returns the cell of a value: the value itself, two quotes when it
// is empty, or a dot when there is none.
func (m Model) valueCell(value *string) cell {
	switch {
	case value == nil:
		return cell{text: m.text("phpini.cell_inherit"), tone: console.ToneFaint}
	case *value == "":
		return cell{text: emptyValue}
	}

	return cell{text: *value}
}

// layerValue returns what the layer says of the directive in the layers
// that were read: nil when it leaves it alone.
func layerValue(row phpini.SettingRow, layer string) *string {
	if layer == globalLayer {
		return row.Global
	}

	return row.Layers[layer]
}

// shownValue returns what the layer says once the pending changes apply.
func (m Model) shownValue(row phpini.SettingRow, layer string) *string {
	if change, found := m.pending[cellKey{face: Settings, layer: layer, name: row.Directive}]; found {
		return change.value
	}

	return layerValue(row, layer)
}

// sameValue reports whether a and b are the same value, where nil is no
// value at all.
func sameValue(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}

// target returns the row and the layer of the cell under the cursor on the
// Settings tab, and false when that is not the current tab or it has no
// row.
func (m Model) target() (phpini.SettingRow, string, bool) {
	data := m.settingsData()
	pos := m.positions[Settings]

	if m.face != Settings || len(data.visible) == 0 {
		return phpini.SettingRow{}, "", false
	}

	layer := globalLayer
	if pos.col > 0 {
		layer = data.versions[pos.col-1]
	}

	return m.candidates()[data.visible[pos.row]], layer, true
}

// setValue gives the cell of layer a value, which is nil to make it
// inherit. A cell that comes back to what its layer says is no change any
// more.
func (m Model) setValue(row phpini.SettingRow, layer string, value *string) Model {
	key := cellKey{face: Settings, layer: layer, name: row.Directive}

	if sameValue(value, layerValue(row, layer)) {
		delete(m.pending, key)
	} else {
		m.pending[key] = pendingCell{value: value}
	}

	return m
}

// inheritCell makes the cell under the cursor inherit, as a pending change.
func (m Model) inheritCell() Model {
	if row, layer, found := m.target(); found {
		m = m.setValue(row, layer, nil)
	}

	return m
}
