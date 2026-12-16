package phpini

import (
	"context"
	"fmt"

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

	return c.printAfter(cmd.Context(), workOf(req.State), func(ctx context.Context) (Writing, error) { return s.SetExtensions(ctx, req) })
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

	return c.finishSync(result, err, len(names))
}
