package project

import (
	"context"
	"errors"

	"github.com/joalvm/phpv/internal/download"
)

// settlePHP changes the PHP of the machine to the one that --yes takes, the
// one where the cursor of the box of the window starts. It reports whether the
// PHP changed. A run with no PHP to go on with ends when there is none to take.
func (c commands) settlePHP(ctx context.Context, sess *session) (changed bool, err error) {
	choice, offered, err := c.offerPHP(ctx, sess)
	if err != nil || !offered {
		return false, err
	}

	row := choice.rows[choice.cursor]
	if row.state == phpActive {
		return false, nil
	}

	return true, c.changePHP(ctx, sess, row)
}

// offerPHP returns the versions that the run can take and whether there is
// any. Without one it says why and goes on with the PHP
// that the machine has, and with none it ends the run. The list of the
// published versions is read now, and the installed ones are offered when it
// cannot be read.
func (c commands) offerPHP(ctx context.Context, sess *session) (phpChoice, bool, error) {
	releases, unread := c.deps.Changer.Releases(ctx)
	if unread != nil && (ctx.Err() != nil || errors.Is(unread, download.ErrInterrupted)) {
		return phpChoice{}, false, unread
	}

	choice, err := sess.s.phpChoice(sess.report, releases, true)
	if err != nil {
		return phpChoice{}, false, err
	}

	offered := len(choice.rows) > 0

	switch {
	case unread != nil:
		return choice, offered, c.warnUnread(sess, choice, unread)
	case !offered:
		return choice, false, c.warnNoneMeets(sess.report.PHP)
	default:
		return choice, true, nil
	}
}

// warnUnread says that the list of the published versions could not be read,
// as unread tells, and what that leaves in choice: the installed ones, or none.
// With none, and no PHP to go on with, unread ends the run.
func (c commands) warnUnread(sess *session, choice phpChoice, unread error) error {
	sess.unread = true
	warning := "project.releases_unreadable"

	if len(choice.rows) == 0 {
		if sess.report.PHP.Minor == "" {
			return unread
		}

		warning = "project.releases_unreadable_none"
	}

	if err := c.out.Warning(warning); err != nil {
		return err
	}

	return c.out.Next("project.releases_unreadable_next")
}

// warnNoneMeets says that no version of PHP meets the project, and that the run
// goes on with the active one. With none active the run ends with the error that
// says it, and the warning would say it twice.
func (c commands) warnNoneMeets(php PHP) error {
	if php.Minor == "" {
		return &NoPHPError{Requires: php.Requires}
	}

	key := "project.php_none_meets"
	args := []any{php.Requires}

	if php.Requires == "" {
		key, args = "project.php_none_meets_project", nil
	}

	return c.out.Warning(key, args...)
}

// changePHP installs, updates and activates the version of row as the commands
// of phpv do, and reads the project again for the new PHP: its header, what was
// done, and the extensions that the new PHP has.
func (c commands) changePHP(ctx context.Context, sess *session, row phpRow) error {
	if err := c.switchPHP(ctx, sess, row); err != nil {
		return err
	}

	if err := c.printHeader(sess.report); err != nil {
		return err
	}

	if err := c.printChanged(sess.report, row); err != nil {
		return err
	}

	return c.printChecks(sess.report, sess.report.Requirements)
}

// printChanged says what the change of PHP did: that the version of row is
// installed or updated, and active.
func (c commands) printChanged(report Report, row phpRow) error {
	return c.out.Done(doneKeyOf(row.state), report.PHP.Version)
}

// switchPHP installs, updates and activates the version of row, and reads the
// project again for it into sess.
func (c commands) switchPHP(ctx context.Context, sess *session, row phpRow) error {
	var err error

	switch row.state {
	case phpNotInstalled:
		err = c.deps.Changer.Install(ctx, row.minor)
	case phpUpdated:
		err = c.deps.Changer.Update(ctx, row.minor)
	case phpActive, phpInstalled:
	}

	if err == nil {
		err = c.deps.Changer.Use(ctx, row.minor)
	}

	if err != nil {
		return err
	}

	sess.report, err = sess.s.Inspect(ctx, Request{Dir: sess.dir})

	return err
}

// doneKeyOf returns the key of the text that says what a change did, for the
// state of the row that was taken.
func doneKeyOf(state phpState) string {
	switch state {
	case phpNotInstalled:
		return "project.php_installed_active"
	case phpUpdated:
		return "project.php_updated_active"
	case phpActive, phpInstalled:
	}

	return "project.php_active"
}
