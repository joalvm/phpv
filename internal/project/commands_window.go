package project

import (
	"context"
	"errors"
	"slices"

	"github.com/joalvm/phpv/internal/console"
)

// inWindow reads the project and opens its window, and once the user leaves it
// prints what stays in the terminal. An error of the project, of the active PHP
// or of the settings shows before the window opens.
func (c commands) inWindow(ctx context.Context, opts options) error {
	sess, err := c.read(ctx, opts, true)
	if err != nil {
		return err
	}

	if err := sess.readable(ctx); err != nil {
		return err
	}

	failed := c.deps.Window(ctx, WindowRequest{Dir: sess.dir, Report: sess.report, Force: opts.force})

	return c.printClosing(ctx, sess, failed)
}

// readable reads what the window needs and the comparison leaves out for a
// project that asks for no extension: the settings of every version, which run
// no PHP, and what the active PHP loads, which runs it.
func (s *session) readable(ctx context.Context) error {
	if _, err := s.s.ini.ExtensionMatrix(""); err != nil {
		return err
	}

	active := s.report.PHP.Minor
	if active == "" || len(s.report.Extensions) > 0 {
		return nil
	}

	_, err := s.s.ini.LoadedExtensions(ctx, active)

	return err
}

// printClosing prints the header as the window left the project and the last
// block, and returns how the command ends: with failed, the error of the last
// change of the window, when there is one, or with a *NoActiveError with no
// active PHP. The error of a change that printed its own block is not printed
// again, and the state of the project takes its place.
func (c commands) printClosing(ctx context.Context, sess *session, failed error) error {
	report, err := sess.s.Inspect(ctx, Request{Dir: sess.dir, AllowNone: true, Applied: true})
	if err != nil {
		if failed != nil {
			return failed
		}

		return err
	}

	if err := c.printHeader(report); err != nil {
		return err
	}

	switch {
	case failed != nil && !errors.Is(failed, console.ErrIncomplete):
		return failed
	case failed == nil && report.PHP.Minor == "":
		return &NoActiveError{}
	}

	if err := c.printState(report); err != nil {
		return err
	}

	return failed
}

// printState prints the last block of a window that left the project of report:
// that it has all that it asks for, or what it lacks, as phpv sync --check says
// it, without the ways out.
func (c commands) printState(report Report) error {
	failed := failedLabels(report.Requirements)
	refused := refusedByComposer(report.Requirements)

	switch {
	case report.PHP.Minor == "":
		return nil
	case len(failed) > 0:
		if names, only := lackedExtensions(report.Requirements); only {
			return c.out.Info(c.texts.Plural("project.check_lacks", len(names)), len(names), names)
		}

		return c.out.Info(c.texts.Plural("project.check_refuses", len(failed)), len(failed), failed)
	case len(refused) > 0:
		return c.out.Info(keyRefused, refused)
	case slices.ContainsFunc(report.Requirements, Check.unknown):
		return c.out.Info(keyChecked)
	}

	return c.out.Done(keyHasEverything)
}
