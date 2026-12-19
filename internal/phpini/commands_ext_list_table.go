package phpini

import "github.com/joalvm/phpv/internal/console"

// loadedTable returns rows as the table that phpv ext list prints: the header,
// then a row for each extension, with a column for each of versions.
func (c commands) loadedTable(versions []string, rows []LoadedRow) [][]console.Cell {
	header := []console.Cell{{Text: c.texts.Text("phpini.header_extension")}}
	for _, version := range versions {
		header = append(header, console.Cell{Text: version})
	}

	table := [][]console.Cell{header}

	for _, row := range rows {
		cells := []console.Cell{{Text: row.Name}}
		for _, version := range versions {
			cells = append(cells, c.loadCell(row.States[version]))
		}

		table = append(table, cells)
	}

	return table
}

// loadCell returns the cell of an extension that a version has in state: its
// word in lower case, in the tone of the state.
func (c commands) loadCell(state LoadState) console.Cell {
	key, tone := loadWord(state)

	return console.Cell{Text: c.texts.Text(key), Tone: tone}
}

// loadWord returns the key of the word that says state, and its tone.
func loadWord(state LoadState) (string, console.Tone) {
	switch state {
	case LoadBuiltIn:
		return "phpini.load_built_in", console.TonePlain
	case LoadActive:
		return "phpini.load_active", console.ToneGood
	case LoadNotLoaded:
		return "phpini.load_not_loaded", console.ToneBad
	case LoadOff:
		return "phpini.load_off", console.ToneFaint
	case LoadMissing:
		return "phpini.load_missing", console.ToneWarning
	case LoadAbsent:
	}

	return "phpini.load_absent", console.ToneFaint
}

// warnNotLoaded prints, for each of rows that some version does not load, a
// warning that names those versions, oldest first, and the arrow with the
// command that turns the extension off.
func (c commands) warnNotLoaded(versions []string, rows []LoadedRow) error {
	for _, row := range rows {
		var failing console.Names

		for _, version := range versions {
			if row.States[version] == LoadNotLoaded {
				failing = append(failing, version)
			}
		}

		if len(failing) == 0 {
			continue
		}

		if err := c.out.Warning(c.texts.Plural("phpini.ext_list_not_loaded", len(failing)), failing, row.Name); err != nil {
			return err
		}

		if err := c.out.Next("phpini.ext_list_not_loaded_next", row.Name); err != nil {
			return err
		}
	}

	return nil
}
