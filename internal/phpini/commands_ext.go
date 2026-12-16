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
