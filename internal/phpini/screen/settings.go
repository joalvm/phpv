package screen

import (
	"github.com/joalvm/phpv/internal/phpini"
)

// maxCellText is how many characters a cell of Settings shows of a value.
// A longer value ends in an ellipsis, and the whole of it shows while the
// cell is edited.
const maxCellText = 14

// emptyValue is how a cell shows a value that is the empty string, so that
// it differs from a cell that inherits.
const emptyValue = `""`

// ellipsis ends a value that a cell clips.
const ellipsis = "…"

// settingsData returns the Settings tab: the directives that a layer sets,
// or that a pending change touches, and, while the filter has a text, the
// ones of the matrix that hold it; with the cell of the global layer, one
// for each version, and the value of the active version at the right. The
// filter lets through the rows whose name holds its text.
func (m model) settingsData() gridData {
	data := gridData{
		titles:   [2]string{m.text("screen.column_directive"), m.text("screen.column_global")},
		versions: m.settings.Versions,
	}

	if m.settings.EffectiveVersion != nil {
		data.tail = m.text("screen.column_effective", *m.settings.EffectiveVersion)
	}

	filter := m.positions[tabSettings].search

	for i, row := range m.candidates() {
		data.rows = append(data.rows, m.settingRow(row, data.versions))

		if filter.matches(row.Directive) {
			data.visible = append(data.visible, i)
		}
	}

	return data
}

// candidates returns the rows of the matrix that the tab draws, in the
// order of the matrix, which is that of the directives. A row that no
// layer sets and no change touches is one only while the filter has a text
// that its name holds.
func (m model) candidates() []phpini.SettingRow {
	filter := m.positions[tabSettings].search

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
func (m model) isSet(row phpini.SettingRow) bool {
	if row.Global != nil {
		return true
	}

	for _, value := range row.Layers {
		if value != nil {
			return true
		}
	}

	for key := range m.pending {
		if key.tab == tabSettings && key.name == row.Directive {
			return true
		}
	}

	return false
}

// settingRow returns the row of a directive.
func (m model) settingRow(row phpini.SettingRow, versions []string) gridRow {
	cells := make([]cell, 0, 1+len(versions))
	cells = append(cells, m.settingCell(row, globalLayer))

	for _, version := range versions {
		cells = append(cells, m.settingCell(row, version))
	}

	return gridRow{name: row.Directive, cells: cells, tail: m.valueCell(row.Effective)}
}

// settingCell returns the cell of a directive in layer: its value, or a dot
// when the layer leaves it to the layers below. A change that no apply has
// written shows its new value, with the mark, and the cell under edit shows
// the text being typed, with the caret.
func (m model) settingCell(row phpini.SettingRow, layer string) cell {
	key := cellKey{tab: tabSettings, layer: layer, name: row.Directive}
	if m.edit.open && m.edit.key == key {
		return cell{text: m.edit.view(), tone: toneStrong}
	}

	_, pending := m.pending[key]

	c := m.valueCell(m.shownValue(row, layer))
	c.pending = pending

	return c
}

// valueCell returns the cell of a value: the value itself, which may be
// empty, or a dot when there is none.
func (m model) valueCell(value *string) cell {
	if value == nil {
		return cell{text: m.text("phpini.cell_inherit"), tone: toneFaint}
	}

	return cell{text: clipped(*value)}
}

// clipped returns value as a cell shows it: two quotes for the empty value,
// and the first characters of a long one, ending in an ellipsis.
func clipped(value string) string {
	runes := []rune(value)

	switch {
	case len(runes) == 0:
		return emptyValue
	case len(runes) > maxCellText:
		return string(runes[:maxCellText-1]) + ellipsis
	}

	return value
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
func (m model) shownValue(row phpini.SettingRow, layer string) *string {
	if change, found := m.pending[cellKey{tab: tabSettings, layer: layer, name: row.Directive}]; found {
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
func (m model) target() (phpini.SettingRow, string, bool) {
	data := m.settingsData()
	pos := m.positions[tabSettings]

	if m.tab != tabSettings || len(data.visible) == 0 {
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
func (m model) setValue(row phpini.SettingRow, layer string, value *string) model {
	key := cellKey{tab: tabSettings, layer: layer, name: row.Directive}

	if sameValue(value, layerValue(row, layer)) {
		delete(m.pending, key)
	} else {
		m.pending[key] = pendingCell{value: value}
	}

	return m
}

// inheritCell makes the cell under the cursor inherit, as a pending change.
func (m model) inheritCell() model {
	if row, layer, found := m.target(); found {
		m = m.setValue(row, layer, nil)
	}

	return m
}
