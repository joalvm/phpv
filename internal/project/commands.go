package project

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/versions"
)

// The flags of phpv sync.
const (
	// flagForce overwrites a php.ini edited by hand.
	flagForce = "force"
	// flagCheck says whether the project can run, and changes nothing.
	flagCheck = "check"
)

// Dependencies is what phpv sync runs on.
type Dependencies struct {
	// Service builds the Service of the command when it runs, not before, so
	// the help of phpv needs no phpv folder.
	Service func() (*Service, error)
	// Changer changes the PHP of the machine when --yes takes another.
	Changer versions.Changer
	// Getwd returns the working folder, which holds the project.
	Getwd func() (string, error)
	// Window opens the window of phpv sync, or is nil when the run prints and
	// asks nothing: without a terminal in the input and the output, and with
	// --yes or --json.
	Window OpenWindow
}

// WindowRequest is what the window of phpv sync opens on.
type WindowRequest struct {
	// Dir is the folder of the project.
	Dir string
	// Report is the project compared with the active PHP, before anything is
	// turned on.
	Report Report
	// Force writes over a php.ini edited by hand without asking.
	Force bool
}

// OpenWindow opens the window of phpv sync and returns when the user leaves it:
// with the error of its last change when that one failed, or with why the
// window could not go on.
type OpenWindow func(ctx context.Context, req WindowRequest) error

// commands builds the cobra commands of the feature.
type commands struct {
	texts *i18n.Translator
	out   *console.Console
	deps  Dependencies
}

// Commands returns phpv sync. Its texts come from texts and its result goes
// through out.
func Commands(texts *i18n.Translator, out *console.Console, deps Dependencies) []*cobra.Command {
	c := commands{texts: texts, out: out, deps: deps}

	return []*cobra.Command{c.sync()}
}

// sync returns phpv sync.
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
	console.AddSwitch(cmd.Flags(), new(bool), flagForce, "", c.texts.Text("project.flag_force"))

	return cmd
}

// options are the flags of a run.
type options struct {
	force bool
	check bool
}

// readOptions reads the flags of cmd. --check with a flag of a run that writes
// is bad usage.
func readOptions(cmd *cobra.Command) (options, error) {
	force, err := cmd.Flags().GetBool(flagForce)
	if err != nil {
		return options{}, fmt.Errorf("read --%s: %w", flagForce, err)
	}

	check, err := cmd.Flags().GetBool(flagCheck)
	if err != nil {
		return options{}, fmt.Errorf("read --%s: %w", flagCheck, err)
	}

	if check && force {
		return options{}, console.UsageError(cmd.CommandPath(), errCheckWrites, "project.check_alone")
	}

	return options{force: force, check: check}, nil
}

// session is a run of phpv sync: where the project is, what the run was
// asked, and what the project says of the PHP that it is compared with now.
type session struct {
	s      *Service
	dir    string
	opts   options
	report Report

	// unread says that the list of the published versions could not be read
	// when the run took a PHP.
	unread bool
}

// run reads the project in the working folder, and opens its window or, when
// there is none, says what it asks for, changes the PHP when it must, and turns
// on its extensions.
func (c commands) run(cmd *cobra.Command) error {
	opts, err := readOptions(cmd)
	if err != nil {
		return err
	}

	if opts.check {
		return c.check(cmd.Context())
	}

	if c.deps.Window != nil {
		return c.inWindow(cmd.Context(), opts)
	}

	sess, err := c.open(cmd.Context(), opts)
	if err != nil {
		return err
	}

	return c.apply(cmd.Context(), sess)
}

// read returns a session with the project of the working folder compared with
// the active PHP. allowNone takes a machine with no PHP too, for a run that may
// choose one.
func (c commands) read(ctx context.Context, opts options, allowNone bool) (*session, error) {
	dir, err := c.deps.Getwd()
	if err != nil {
		return nil, fmt.Errorf("read the working folder: %w", err)
	}

	s, err := c.deps.Service()
	if err != nil {
		return nil, err
	}

	// The run reads which versions there are before it writes, so it puts back
	// first what an interrupted one left.
	if err := s.ini.Recover(ctx); err != nil {
		return nil, err
	}

	sess := &session{s: s, dir: dir, opts: opts}

	sess.report, err = s.Inspect(ctx, Request{Dir: dir, AllowNone: allowNone})

	return sess, err
}

// open reads the project, says what it asks for and how the PHP of the machine
// stands to it, and takes with --yes the PHP that it can use when that one does
// not meet it. When the PHP does not meet it and none is taken, the run ends
// there, with nothing written.
func (c commands) open(ctx context.Context, opts options) (*session, error) {
	sess, err := c.read(ctx, opts, c.out.Yes())
	if err != nil {
		return nil, err
	}

	if err := c.printHeader(sess.report); err != nil {
		return nil, err
	}

	if err := c.warnProject(sess.report); err != nil {
		return nil, err
	}

	if !sess.report.NeedsAnotherPHP() {
		return sess, nil
	}

	return sess, c.takeOrStop(ctx, sess)
}

// takeOrStop takes with --yes the PHP that the project can use, and otherwise
// ends the run.
func (c commands) takeOrStop(ctx context.Context, sess *session) error {
	if c.out.Yes() {
		changed, err := c.settlePHP(ctx, sess)
		if err != nil || changed {
			return err
		}
	}

	return c.stopUnchosen(sess)
}

// stopUnchosen ends a run whose PHP does not meet the project and that takes no
// other: it says how to choose one, unless the run could and found none, and
// nothing is written.
// It returns console.ErrIncomplete, after the document of the run.
func (c commands) stopUnchosen(sess *session) error {
	// Without a version that meets the project, choosing one changes nothing.
	if !c.out.Yes() {
		if err := c.out.Next("project.php_choose"); err != nil {
			return err
		}
	}

	result := phpini.Unsynced(sess.report.PHP.Minor)
	if sess.unread {
		result.Notices = append(result.Notices, phpini.Notice{Code: noticeReleasesUnreadable})
	}

	return c.out.Incomplete(document{Report: sess.report, SyncResult: result}, console.ErrIncomplete)
}
