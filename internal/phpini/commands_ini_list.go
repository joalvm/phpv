package phpini

import "github.com/joalvm/phpv/internal/console"

// settingGrid returns matrix as the table that phpv ini list prints: the
// header, then a row for each directive, with a column for the global
// layer, one for each version and, when a version gives the effective
// value, one for it.
func (c commands) settingGrid(matrix SettingMatrix) string {
	titles := []string{c.texts.Text("phpini.header_directive"), c.texts.Text("phpini.header_global")}
	titles = append(titles, matrix.Versions...)

	if matrix.EffectiveVersion != nil {
		titles = append(titles, c.texts.Text("phpini.header_effective", *matrix.EffectiveVersion))
	}

	header := make([]console.Cell, 0, len(titles))
	for _, title := range titles {
		header = append(header, console.Cell{Text: title, Tone: console.ToneStrong})
	}

	rows := [][]console.Cell{header}

	for _, row := range matrix.Settings {
		cells := []console.Cell{{Text: row.Directive}, c.valueCell(row.Global)}

		for _, version := range matrix.Versions {
			cells = append(cells, c.valueCell(row.Layers[version]))
		}

		if matrix.EffectiveVersion != nil {
			cells = append(cells, c.valueCell(row.Effective))
		}

		rows = append(rows, cells)
	}

	return c.out.Grid(rows)
}

// valueCell returns the cell of a value, which is nil when the layer
// inherits or the PHP does not know the directive. The empty value reads
// as "".
func (c commands) valueCell(value *string) console.Cell {
	switch {
	case value == nil:
		return console.Cell{Text: c.texts.Text("phpini.cell_inherit"), Tone: console.ToneFaint}
	case *value == "":
		return console.Cell{Text: `""`}
	}

	return console.Cell{Text: *value}
}
