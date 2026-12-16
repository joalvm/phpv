package phpini

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/composer"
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
		c.syncExtensions(),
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

// syncExtensions returns phpv ext sync, which turns on the extensions that
// the Composer files of the working folder require.
func (c commands) syncExtensions() *cobra.Command {
	var force, dryRun *bool

	cmd := &cobra.Command{
		Use:   "sync",
		Short: c.texts.Text("phpini.ext_sync_short"),
		Long:  c.texts.Text("phpini.ext_sync_long"),
		Args: func(cmd *cobra.Command, args []string) error {
			return console.ExactArguments(cmd.CommandPath(), 0, len(args))
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return c.runSync(cmd, SyncRequest{Force: *force, DryRun: *dryRun})
		},
	}

	force = c.addForce(cmd)
	dryRun = new(bool)
	console.AddSwitch(cmd.Flags(), dryRun, flagDryRun, "", c.texts.Text("phpini.flag_dry_run"))

	return cmd
}

// runSync reads the project in the working folder, syncs its extensions in
// the layer that --php names, and prints what it did.
func (c commands) runSync(cmd *cobra.Command, req SyncRequest) error {
	version, err := target(cmd)
	if err != nil {
		return err
	}

	dir, err := c.getwd()
	if err != nil {
		return fmt.Errorf("read the working folder: %w", err)
	}

	project, err := composer.ReadProject(dir)
	if err != nil {
		return err
	}

	names := project.ExtensionNames()

	s, err := c.service()
	if err != nil {
		return err
	}

	req.Version, req.Names = version, names

	result, err := s.SyncExtensions(cmd.Context(), req)
	if err != nil {
		return err
	}

	return c.printSync(result, len(names))
}

// printSync prints what a sync did, or result as its document with --json:
// the lines of the writing, the names built in and whether it was a dry
// run, and then, on stderr, what the sync could not turn on. It returns
// console.ErrIncomplete when PHP could not load some name. required is how
// many extensions the project requires.
func (c commands) printSync(result SyncResult, required int) error {
	lines := c.writingLines(result.Writing)

	if len(result.BuiltIn) > 0 {
		lines = append(lines, c.texts.Text("phpini.sync_built_in", strings.Join(result.BuiltIn, ", ")))
	}

	if len(lines) == 0 {
		lines = append(lines, c.syncEmptyLine(required))
	}

	if result.DryRun {
		lines = append(lines, c.texts.Text("phpini.sync_dry_run"))
	}

	if err := c.out.Print(strings.Join(lines, "\n"), result); err != nil {
		return err
	}

	if err := c.printNotices(result.Writing); err != nil {
		return err
	}

	return c.warnSync(result)
}

// warnSync prints on stderr what the sync could not turn on: the names that
// need PECL, which leave the exit code at 0, and the names that PHP could not
// load, which end the command with console.ErrIncomplete, as the sync asked
// for more than it could do.
func (c commands) warnSync(result SyncResult) error {
	for _, pecl := range result.NeedsPECL {
		if err := c.out.Warn(c.texts.Text("phpini.notice_needs_pecl", pecl.Name, strings.Join(pecl.Versions, ", "))); err != nil {
			return err
		}
	}

	for _, left := range result.NotLoaded {
		if err := c.out.Warn(c.texts.Text("phpini.notice_not_loaded", left.Name, left.Version, left.Reason)); err != nil {
			return err
		}
	}

	if len(result.NotLoaded) > 0 {
		return console.ErrIncomplete
	}

	return nil
}

// syncEmptyLine says why a sync turned nothing on and left nothing out:
// the project requires no extension, or none of them is left to turn on.
func (c commands) syncEmptyLine(required int) string {
	if required == 0 {
		return c.texts.Text("phpini.sync_none")
	}

	return c.texts.Text("phpini.sync_nothing")
}
