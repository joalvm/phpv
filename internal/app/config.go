package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini/screen"
)

// errNoTerminal is the error of the screen when stdin or stdout is not a
// terminal, or when --json asks for a document: a screen has no use for
// either.
var errNoTerminal = errors.New("the screen needs a terminal on stdin and on stdout, and no --json")

// newConfigCommand returns phpv config, which opens the screen.
func newConfigCommand(translator *i18n.Translator, deps Deps) *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "config",
		Short: translator.Text("app.config_short"),
		Long:  translator.Text("app.config_long"),
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return openScreen(cmd.Context(), translator, deps, force)
		},
	}

	console.AddSwitch(cmd.Flags(), &force, "force", "", translator.Text("app.flag_force"))

	return cmd
}

// screenAvailable reports whether the run can open the screen: a terminal
// on stdin and on stdout, and no --json.
func screenAvailable(deps Deps) bool {
	return deps.StdinIsTerminal && deps.StdoutIsTerminal && !readGlobalFlags(deps.Args).json
}

// openScreen opens the screen of the layers, which returns when the user
// quits, and returns errNoTerminal when the run cannot show it. force lets
// a change overwrite a php.ini that someone edited by hand.
func openScreen(ctx context.Context, translator *i18n.Translator, deps Deps, force bool) error {
	if !screenAvailable(deps) {
		return errNoTerminal
	}

	// The screen owns the terminal, so this console has no --verbose: a line
	// of detail would land in the middle of what the screen draws.
	out := newConsole(deps, globalFlags{}, translator)

	service, err := phpiniService(deps, out)()
	if err != nil {
		return err
	}

	err = screen.Run(ctx, screen.Options{
		Service:    service,
		Translator: translator,
		Errors:     errorTable(),
		Stdin:      deps.Stdin,
		Stdout:     deps.Stdout,
		Color:      showColor(deps, readGlobalFlags(deps.Args)),
		Force:      force,
	})
	if err != nil {
		return fmt.Errorf("open the screen: %w", err)
	}

	return nil
}
