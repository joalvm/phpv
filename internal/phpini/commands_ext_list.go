package phpini

import (
	"maps"
	"slices"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
)

// listExtensions returns phpv ext list, which prints the matrix of
// extensions as a table, or as one document with --json.
func (c commands) listExtensions() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: c.texts.Text("phpini.ext_list_short"),
		Long:  c.texts.Text("phpini.ext_list_long"),
		Args: func(cmd *cobra.Command, args []string) error {
			return console.ExactArguments(cmd.CommandPath(), 0, len(args))
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			version, err := target(cmd)
			if err != nil {
				return err
			}

			s, err := c.service()
			if err != nil {
				return err
			}

			matrix, err := s.ExtensionMatrix(version)
			if err != nil {
				return err
			}

			return c.printExtensions(matrix)
		},
	}
}

// printExtensions prints the extensions that some layer names as a table,
// the names of the others, what the marks of the table mean, and how to change
// them; or matrix as its document with --json. A matrix with no extension
// prints the topic alone.
func (c commands) printExtensions(matrix ExtensionMatrix) error {
	if len(matrix.Extensions) == 0 {
		if err := c.out.Topic(console.BadgeExtensions, "phpini.ext_list_empty"); err != nil {
			return err
		}

		return c.out.Document(matrix)
	}

	named := slices.DeleteFunc(slices.Clone(matrix.Extensions), func(row ExtensionRow) bool { return !namedByALayer(row) })
	others := offEverywhere(matrix.Extensions)

	title, args := "phpini.ext_list_title", []any{len(named), len(others)}
	if len(named) == 0 {
		title, args = "phpini.ext_list_none", []any{len(others)}
	}

	if err := c.out.Topic(console.BadgeExtensions, title, args...); err != nil {
		return err
	}

	if err := c.printNamesAndMarks(matrix.Versions, named, others); err != nil {
		return err
	}

	if err := c.out.Detail("phpini.ext_list_change"); err != nil {
		return err
	}

	return c.out.Document(matrix)
}

// printNamesAndMarks prints the extensions that some layer names as a table,
// then the names of the others, and then what the marks of the table mean. What
// has no extension to show prints nothing.
func (c commands) printNamesAndMarks(versions []string, named []ExtensionRow, others []string) error {
	if len(named) > 0 {
		if err := c.out.Table(c.extensionRows(versions, named)); err != nil {
			return err
		}
	}

	if len(others) > 0 {
		if err := c.out.Listing("phpini.ext_list_off", others); err != nil {
			return err
		}
	}

	return c.explainMarks(named)
}

// namedByALayer reports whether the global layer or the layer of a version
// of the matrix says something of the extension of row.
func namedByALayer(row ExtensionRow) bool {
	return row.Global != ExtensionInherit || slices.ContainsFunc(slices.Collect(maps.Values(row.Layers)), func(state ExtensionState) bool {
		return state != ExtensionInherit
	})
}

// offEverywhere returns the names of the extensions that no layer says
// anything of, which no version loads.
func offEverywhere(rows []ExtensionRow) []string {
	var names []string

	for _, row := range rows {
		if !namedByALayer(row) {
			names = append(names, row.Name)
		}
	}

	return names
}

// explainMarks prints what the marks of the table mean: the one of a cell that
// inherits and, when some cell has it, the one of a missing DLL.
func (c commands) explainMarks(named []ExtensionRow) error {
	if len(named) == 0 {
		return nil
	}

	if slices.ContainsFunc(named, hasMissing) {
		return c.out.Legend("phpini.ext_list_marks")
	}

	return c.out.Legend("phpini.ext_list_inherit")
}

// hasMissing reports whether some version of the matrix has no DLL for the
// extension of row, and its layer does not turn it off.
func hasMissing(row ExtensionRow) bool {
	for version := range row.Effective {
		if missingIn(row, version) {
			return true
		}
	}

	return false
}

// missingIn reports whether the cell of version in row says missing: the
// version has no DLL of the extension and its layer does not turn it off. A
// layer that turns off what the version lacks says off, which is true; one
// that turns on a DLL that went away says missing, which is what the user
// has to know.
func missingIn(row ExtensionRow, version string) bool {
	return row.Effective[version] == EffectiveMissing && row.Layers[version] != ExtensionOff
}

// extensionRows returns rows as the table that phpv ext list prints: the
// header, then a row for each extension, with a column for the global layer
// and one for each of versions.
func (c commands) extensionRows(versions []string, rows []ExtensionRow) [][]console.Cell {
	header := []console.Cell{
		{Text: c.texts.Text("phpini.header_extension")},
		{Text: c.texts.Text("phpini.header_global")},
	}

	for _, version := range versions {
		header = append(header, console.Cell{Text: version})
	}

	table := [][]console.Cell{header}

	for _, row := range rows {
		cells := []console.Cell{{Text: row.Name}, c.stateCell(row.Global)}

		for _, version := range versions {
			cells = append(cells, c.versionCell(row, version))
		}

		table = append(table, cells)
	}

	return table
}

// versionCell returns the cell of version in row: missing, or what its layer
// says.
func (c commands) versionCell(row ExtensionRow, version string) console.Cell {
	if missingIn(row, version) {
		return console.Cell{Text: c.texts.Text("phpini.cell_missing"), Tone: console.ToneWarning}
	}

	return c.stateCell(row.Layers[version])
}

// stateCell returns the cell of a layer that says state of an extension.
func (c commands) stateCell(state ExtensionState) console.Cell {
	switch state {
	case ExtensionOn:
		return console.Cell{Text: c.texts.Text("phpini.cell_on"), Tone: console.ToneGood}
	case ExtensionOff:
		return console.Cell{Text: c.texts.Text("phpini.cell_off"), Tone: console.ToneBad}
	case ExtensionInherit:
	}

	return console.Cell{Text: c.texts.Text("phpini.cell_inherit"), Tone: console.ToneFaint}
}
