package app

import (
	"context"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/project"
	"github.com/joalvm/phpv/internal/screen/syncwindow"
	"github.com/joalvm/phpv/internal/screen/window"
)

// syncWindow returns what opens the window of phpv sync, or nil for a run that
// only prints: one without a terminal on stdin and on stdout, or with --json or
// --yes.
func syncWindow(translator *i18n.Translator, deps Deps) project.OpenWindow {
	flags := readGlobalFlags(deps.Args)
	if !screenAvailable(deps) || flags.yes {
		return nil
	}

	return func(ctx context.Context, req project.WindowRequest) error {
		deps := deps

		// The window owns the terminal, so this console has no --verbose, and
		// the downloads report to the row of the window that shows them.
		out := newConsole(deps, globalFlags{}, translator)
		feed := &window.Feed{}
		deps.progress = feed.Report

		ini, err := phpiniService(deps, out)()
		if err != nil {
			return err
		}

		projects, err := projectService(deps, out)()
		if err != nil {
			return err
		}

		installed, err := versionsService(deps, out)()
		if err != nil {
			return err
		}

		return syncwindow.Run(ctx, syncwindow.Options{
			Config:     ini,
			Report:     req.Report,
			Projects:   projects,
			Dir:        req.Dir,
			Versions:   installed,
			Feed:       feed,
			Translator: translator,
			Errors:     errorTable(),
			Color:      showColor(deps, flags),
			Force:      req.Force,
			Stdin:      deps.Stdin,
			Stdout:     deps.Stdout,
		})
	}
}
