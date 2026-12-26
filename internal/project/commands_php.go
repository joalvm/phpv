package project

import (
	"context"
	"errors"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/picker"
)

// phpWidths returns the least width of each column of the box of PHP: the
// name, the patch, the note, and what Enter does. They keep the box of every
// project alike when its texts are short.
func phpWidths() []int {
	return []int{10, 9, 23, 22}
}

// settlePHP offers the PHP that the project can use, and changes the PHP of
// the machine to the one that the user chooses, or to the one that --yes takes.
// It reports whether the PHP changed. byItself says that the box opens by
// itself, since the PHP does not meet the project, and not because the user
// asked for it. A run with no PHP to go on with ends when nothing is chosen.
func (c commands) settlePHP(ctx context.Context, sess *session, byItself bool) (changed bool, err error) {
	choice, offered, err := c.offerPHP(ctx, sess, byItself)
	if err != nil || !offered {
		return false, err
	}

	row, chosen, err := c.pickPHP(ctx, sess, choice, byItself)
	if err != nil || !chosen {
		return false, err
	}

	sess.changed = true

	return true, c.changePHP(ctx, sess, row)
}

// offerPHP returns the versions that the user can choose from and whether
// there is any to choose. Without one it says why and goes on with the PHP
// that the machine has, and with none it ends the run. The list of the
// published versions is read now, and the installed ones are offered when it
// cannot be read.
func (c commands) offerPHP(ctx context.Context, sess *session, byItself bool) (phpChoice, bool, error) {
	releases, unread := c.changer.Releases(ctx)
	if unread != nil && (ctx.Err() != nil || errors.Is(unread, download.ErrInterrupted)) {
		return phpChoice{}, false, unread
	}

	choice, err := sess.s.phpChoice(sess.report, releases, byItself)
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

// pickPHP returns the row that the user takes in the box, or that --yes takes,
// and false when the user goes on with the PHP that the machine has. With no
// PHP active, leaving the box ends the run with console.ErrIncomplete, as
// ctrl+c does.
func (c commands) pickPHP(ctx context.Context, sess *session, choice phpChoice, byItself bool) (phpRow, bool, error) {
	if !c.out.Interactive() {
		row := choice.rows[choice.cursor]

		return row, row.state != phpActive, nil
	}

	var result picker.Result

	err := c.out.Box(func(terminal console.Terminal) (bool, error) {
		var asked error

		result, asked = picker.ChooseOne(ctx, c.phpOptions(sess.report.PHP, choice, byItself, terminal))

		return result.Answer == picker.Chosen, asked
	})

	switch {
	case errors.Is(err, picker.ErrInterrupted):
		return phpRow{}, false, console.ErrIncomplete
	case err != nil:
		return phpRow{}, false, err
	case result.Answer == picker.Left && sess.report.PHP.Minor == "":
		return phpRow{}, false, console.ErrIncomplete
	case result.Answer == picker.Left:
		return phpRow{}, false, nil
	}

	row := choice.rows[result.Rows[0]]

	return row, row.state != phpActive, nil
}

// changePHP installs, updates and activates the version of row as the commands
// of phpv do, and reads the project again for the new PHP: its header, what was
// done, and the extensions that the new PHP has.
func (c commands) changePHP(ctx context.Context, sess *session, row phpRow) error {
	if err := c.switchPHP(ctx, sess, row); err != nil {
		return err
	}

	if err := c.printHeader(sess.report, ""); err != nil {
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
		err = c.changer.Install(ctx, row.minor)
	case phpUpdated:
		err = c.changer.Update(ctx, row.minor)
	case phpActive, phpInstalled:
	}

	if err == nil {
		err = c.changer.Use(ctx, row.minor)
	}

	if err != nil {
		return err
	}

	sess.report, err = sess.s.Inspect(ctx, Request{Dir: sess.dir})

	return err
}

// doneKeyOf returns the key of the text that says what a change did, for the
// state of the row that the user took.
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
