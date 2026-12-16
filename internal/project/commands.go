package project

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
)

// The flags of phpv sync.
const (
	// flagPHP picks the minor version that the project is compared with,
	// and whose layer the run writes, in place of the active version and
	// the global layer.
	flagPHP = "php"
	// flagForce overwrites a php.ini edited by hand.
	flagForce = "force"
	// flagDryRun writes nothing and says what the command would change.
	flagDryRun = "dry-run"
)

// commands builds the cobra commands of the feature.
type commands struct {
	texts *i18n.Translator
	out   *console.Console

	// service builds the Service when a command runs.
	service func() (*Service, error)
	// getwd returns the working folder, where the project is.
	getwd func() (string, error)
}

// Commands returns phpv sync. Its texts come from texts and its result goes
// through out. service builds the Service of the command when it runs, not
// before, so the help of phpv needs no phpv folder. getwd returns the
// working folder, which holds the project.
func Commands(
	texts *i18n.Translator, out *console.Console, service func() (*Service, error), getwd func() (string, error),
) []*cobra.Command {
	c := commands{texts: texts, out: out, service: service, getwd: getwd}

	cmd := c.sync()
	cmd.Flags().String(flagPHP, "", texts.Text("project.flag_php"))

	return []*cobra.Command{cmd}
}

// ExtSync returns phpv ext sync, which is phpv sync under its old name: the
// same command, hidden from every help. It reads --php from the group ext,
// which has the flag for all its commands.
func ExtSync(
	texts *i18n.Translator, out *console.Console, service func() (*Service, error), getwd func() (string, error),
) *cobra.Command {
	cmd := commands{texts: texts, out: out, service: service, getwd: getwd}.sync()
	cmd.Hidden = true

	return cmd
}

// sync returns the command, without --php.
func (c commands) sync() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sync",
		Short: c.texts.Text("project.sync_short"),
		Long:  c.texts.Text("project.sync_long"),
		Args: func(cmd *cobra.Command, args []string) error {
			return console.ExactArguments(cmd.CommandPath(), 0, len(args))
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return c.run(cmd)
		},
	}

	console.AddSwitch(cmd.Flags(), new(bool), flagDryRun, "", c.texts.Text("project.flag_dry_run"))
	console.AddSwitch(cmd.Flags(), new(bool), flagForce, "", c.texts.Text("project.flag_force"))

	return cmd
}

// options are the flags of a run.
type options struct {
	// version is the minor version of --php, or "" for the active version
	// and the global layer.
	version string
	dryRun  bool
	force   bool
}

// readOptions reads the flags of cmd. A --php that is not a minor version is
// an error of the phpv folder rules, which versions.ErrorTable maps as bad
// usage.
func readOptions(cmd *cobra.Command) (options, error) {
	version, err := cmd.Flags().GetString(flagPHP)
	if err != nil {
		return options{}, fmt.Errorf("read --%s: %w", flagPHP, err)
	}

	if cmd.Flags().Changed(flagPHP) {
		if err := home.ValidateMinor(version); err != nil {
			return options{}, fmt.Errorf("read --%s: %w", flagPHP, err)
		}
	}

	dryRun, err := cmd.Flags().GetBool(flagDryRun)
	if err != nil {
		return options{}, fmt.Errorf("read --%s: %w", flagDryRun, err)
	}

	force, err := cmd.Flags().GetBool(flagForce)
	if err != nil {
		return options{}, fmt.Errorf("read --%s: %w", flagForce, err)
	}

	return options{version: version, dryRun: dryRun, force: force}, nil
}

// run reads the project in the working folder, says what it asks for, and
// turns on its extensions.
func (c commands) run(cmd *cobra.Command) error {
	opts, err := readOptions(cmd)
	if err != nil {
		return err
	}

	dir, err := c.getwd()
	if err != nil {
		return fmt.Errorf("read the working folder: %w", err)
	}

	s, err := c.service()
	if err != nil {
		return err
	}

	report, err := s.Inspect(cmd.Context(), Request{Dir: dir, Version: opts.version})
	if err != nil {
		return err
	}

	if err := c.printHeader(report, opts.version); err != nil {
		return err
	}

	if err := c.warnPHP(report.PHP); err != nil {
		return err
	}

	chosen, proceed, err := c.choose(cmd.Context(), report, opts)
	if err != nil || !proceed {
		return err
	}

	return c.apply(cmd.Context(), s, report, opts, chosen)
}
