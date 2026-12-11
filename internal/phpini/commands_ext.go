package phpini

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
)

// ext returns phpv ext, the group of the extension commands.
func (c commands) ext() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ext",
		Short: c.texts.Text("phpini.ext_short"),
		Long:  c.texts.Text("phpini.ext_long"),
		RunE:  runGroup,
	}

	cmd.PersistentFlags().String(flagPHP, "", c.texts.Text("phpini.flag_php"))
	cmd.AddCommand(
		c.listExtensions(),
		c.setExtensions("enable", ExtensionOn),
		c.setExtensions("disable", ExtensionOff),
		c.setExtensions("reset", ExtensionInherit),
	)

	return cmd
}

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

			return c.out.Print(c.extensionGrid(matrix), matrix)
		},
	}
}

// extensionGrid returns matrix as the table that phpv ext list prints:
// the header, then a row for each extension, with a column for the global
// layer and one for each version.
func (c commands) extensionGrid(matrix ExtensionMatrix) string {
	header := []console.Cell{
		{Text: c.texts.Text("phpini.header_extension"), Tone: console.ToneStrong},
		{Text: c.texts.Text("phpini.header_global"), Tone: console.ToneStrong},
	}

	for _, version := range matrix.Versions {
		header = append(header, console.Cell{Text: version, Tone: console.ToneStrong})
	}

	rows := [][]console.Cell{header}

	for _, row := range matrix.Extensions {
		cells := []console.Cell{{Text: row.Name}, c.stateCell(row.Global)}

		for _, version := range matrix.Versions {
			cells = append(cells, c.versionCell(row, version))
		}

		rows = append(rows, cells)
	}

	return c.out.Grid(rows)
}

// versionCell returns the cell of version in row: missing when the version
// has no DLL of the extension and its layer does not turn it off, and what
// its layer says otherwise. A layer that turns off what the version lacks
// says off, which is true; one that turns on a DLL that went away says
// missing, which is what the user has to know.
func (c commands) versionCell(row ExtensionRow, version string) console.Cell {
	if row.Effective[version] == EffectiveMissing && row.Layers[version] != ExtensionOff {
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

// setExtensions returns phpv ext <name>, which puts the extensions that
// its arguments name in state.
func (c commands) setExtensions(name string, state ExtensionState) *cobra.Command {
	var force *bool

	cmd := &cobra.Command{
		Use:   name + " <extension>...",
		Short: c.texts.Text("phpini.ext_" + name + "_short"),
		Long:  c.texts.Text("phpini.ext_" + name + "_long"),
		Args: func(cmd *cobra.Command, args []string) error {
			return console.LeastArguments(cmd.CommandPath(), 1, len(args))
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return c.writeExtensions(cmd, ExtensionRequest{Names: args, State: state, Force: *force})
		},
	}

	force = c.addForce(cmd)

	return cmd
}

// writeExtensions builds the Service, makes req in the layer that --php
// names, and prints what it did.
func (c commands) writeExtensions(cmd *cobra.Command, req ExtensionRequest) error {
	version, err := target(cmd)
	if err != nil {
		return err
	}

	s, err := c.service()
	if err != nil {
		return err
	}

	req.Version = version

	return c.printAfter(cmd.Context(), func(ctx context.Context) (Writing, error) { return s.SetExtensions(ctx, req) })
}

// printAfter runs a writing command and prints its Writing, or returns the
// error that stopped it, with nothing printed.
func (c commands) printAfter(ctx context.Context, write func(context.Context) (Writing, error)) error {
	writing, err := write(ctx)
	if err != nil {
		return err
	}

	return c.printWriting(writing)
}
