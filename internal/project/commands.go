package project

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/versions"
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
	// flagCheck says whether the project can run, and changes nothing.
	flagCheck = "check"
)

// commands builds the cobra commands of the feature.
type commands struct {
	texts *i18n.Translator
	out   *console.Console

	// service builds the Service when a command runs.
	service func() (*Service, error)
	// changer changes the PHP of the machine when the user chooses another.
	changer versions.Changer
	// getwd returns the working folder, where the project is.
	getwd func() (string, error)
}

// Commands returns phpv sync. Its texts come from texts and its result goes
// through out. service builds the Service of the command when it runs, not
// before, so the help of phpv needs no phpv folder. changer changes the PHP
// when the project asks for another. getwd returns the working folder, which
// holds the project.
func Commands(
	texts *i18n.Translator, out *console.Console, service func() (*Service, error), changer versions.Changer,
	getwd func() (string, error),
) []*cobra.Command {
	c := commands{texts: texts, out: out, service: service, changer: changer, getwd: getwd}

	cmd := c.sync()
	cmd.Flags().String(flagPHP, "", texts.Text("project.flag_php"))

	return []*cobra.Command{cmd}
}

// ExtSync returns phpv ext sync, which is phpv sync under its old name: the
// same command, hidden from every help. It reads --php from the group ext,
// which has the flag for all its commands.
func ExtSync(
	texts *i18n.Translator, out *console.Console, service func() (*Service, error), changer versions.Changer,
	getwd func() (string, error),
) *cobra.Command {
	cmd := commands{texts: texts, out: out, service: service, changer: changer, getwd: getwd}.sync()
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

	console.AddSwitch(cmd.Flags(), new(bool), flagCheck, "", c.texts.Text("project.flag_check"))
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
	check   bool
}

// readOptions reads the flags of cmd. A --php that is not a minor version is
// an error of the phpv folder rules, which versions.ErrorTable maps as bad
// usage, and --check with a flag of a run that writes is bad usage too.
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

	check, err := cmd.Flags().GetBool(flagCheck)
	if err != nil {
		return options{}, fmt.Errorf("read --%s: %w", flagCheck, err)
	}

	if check && (dryRun || force) {
		return options{}, console.UsageError(cmd.CommandPath(), errCheckWrites, "project.check_alone")
	}

	return options{version: version, dryRun: dryRun, force: force, check: check}, nil
}

// session is a run of phpv sync: where the project is, what the run was
// asked, and what the project says of the PHP that it is compared with now.
type session struct {
	s      *Service
	dir    string
	opts   options
	report Report

	// changed says that the run changed the PHP of the machine.
	changed bool

	// unread says that the list of the published versions could not be read
	// when the run offered or took a PHP.
	unread bool
}

// canChange reports whether the run may change the PHP of the machine: it was
// not told which PHP to compare with, it writes, and someone answers, the user
// at the box or --yes.
func (c commands) canChange(opts options) bool {
	return opts.version == "" && !opts.dryRun && (c.out.Interactive() || c.out.Yes())
}

// opensByItself reports whether the box of PHP opens by itself: the PHP that
// the project is compared with does not meet it, or there is none.
func (s *session) opensByItself() bool {
	return s.opts.version == "" && s.report.NeedsAnotherPHP()
}

// run reads the project in the working folder, says what it asks for, changes
// the PHP when it must, and turns on its extensions.
func (c commands) run(cmd *cobra.Command) error {
	opts, err := readOptions(cmd)
	if err != nil {
		return err
	}

	if opts.check {
		return c.check(cmd.Context(), opts)
	}

	sess, err := c.open(cmd.Context(), opts)
	if err != nil {
		return err
	}

	chosen, proceed, err := c.choose(cmd.Context(), sess)
	if err != nil || !proceed {
		return err
	}

	return c.apply(cmd.Context(), sess, chosen)
}

// open reads the project, says what it asks for and how the PHP of the machine
// stands to it, and offers the PHP that it can use when that one does not meet
// it and the run may change it. When the PHP does not meet it and nobody
// chooses one, the run ends there, with nothing written.
func (c commands) open(ctx context.Context, opts options) (*session, error) {
	dir, err := c.getwd()
	if err != nil {
		return nil, fmt.Errorf("read the working folder: %w", err)
	}

	s, err := c.service()
	if err != nil {
		return nil, err
	}

	// A run that writes reads which versions there are before it writes, so
	// it puts back first what an interrupted one left.
	if !opts.dryRun {
		if err := s.ini.Recover(ctx); err != nil {
			return nil, err
		}
	}

	sess := &session{s: s, dir: dir, opts: opts}
	canChange := c.canChange(opts)

	sess.report, err = s.Inspect(ctx, Request{Dir: dir, Version: opts.version, AllowNone: canChange})
	if err != nil {
		return nil, err
	}

	if err := c.printHeader(sess.report, opts.version); err != nil {
		return nil, err
	}

	if err := c.warnProject(sess.report); err != nil {
		return nil, err
	}

	if !sess.opensByItself() {
		return sess, nil
	}

	return sess, c.chooseOrStop(ctx, sess)
}

// chooseOrStop offers the PHP that the project can use, in a run that may
// change it, and otherwise ends the run.
func (c commands) chooseOrStop(ctx context.Context, sess *session) error {
	if c.canChange(sess.opts) {
		// Who leaves the box chooses the PHP that the machine has.
		changed, err := c.settlePHP(ctx, sess, true)
		if err != nil || changed || c.out.Interactive() {
			return err
		}
	}

	return c.stopUnchosen(sess)
}

// stopUnchosen ends a run whose PHP does not meet the project and for which
// nobody chooses another: it says how to choose one, unless the run could and
// found none, and nothing is written.
// It returns console.ErrIncomplete, after the document of the run.
func (c commands) stopUnchosen(sess *session) error {
	// Without a version that meets the project, choosing one changes nothing.
	if !c.canChange(sess.opts) {
		if err := c.out.Next("project.php_choose"); err != nil {
			return err
		}
	}

	result := phpini.Unsynced(sess.opts.dryRun)
	if sess.unread {
		result.Notices = append(result.Notices, phpini.Notice{Code: noticeReleasesUnreadable})
	}

	return c.out.Incomplete(document{Report: sess.report, SyncResult: result}, console.ErrIncomplete)
}
