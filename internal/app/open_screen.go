package app

import (
	"context"
	"fmt"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/screen"
)

// screenAvailable reports whether the run can open the screen: a terminal
// on stdin and on stdout, and no --json.
func screenAvailable(deps Deps) bool {
	return deps.StdinIsTerminal && deps.StdoutIsTerminal && !readGlobalFlags(deps.Args).json
}

// openScreen opens the screen, which returns when the user quits. The run
// must have it, as screenAvailable says.
func openScreen(ctx context.Context, translator *i18n.Translator, deps Deps) error {
	// The screen owns the terminal, so this console has no --verbose: a line
	// of detail would land in the middle of what the screen draws.
	out := newConsole(deps, globalFlags{}, translator)

	// The downloads of a change that the screen runs report to the row that
	// shows it, not to the console, whose line of progress would land in the
	// middle of the screen.
	feed := &screen.Feed{}
	deps.progress = feed.Report

	service, err := phpiniService(deps, out)()
	if err != nil {
		return err
	}

	installed, err := versionsService(deps, out)()
	if err != nil {
		return err
	}

	checker, err := doctorService(deps)()
	if err != nil {
		return err
	}

	projects, err := projectService(deps, out)()
	if err != nil {
		return err
	}

	err = screen.Run(ctx, screen.Options{
		Service:    service,
		Versions:   installed,
		Doctor:     checker,
		Project:    projects,
		Translator: translator,
		Dir:        workingFolder(deps),
		Open:       startingTab(deps),
		Errors:     errorTable(),
		Stdin:      deps.Stdin,
		Stdout:     deps.Stdout,
		Color:      showColor(deps, readGlobalFlags(deps.Args)),
		Feed:       feed,
	})
	if err != nil {
		return fmt.Errorf("open the screen: %w", err)
	}

	return nil
}

// startingTab returns the tab that phpv opens the screen on: Project inside a
// project, where the user comes to turn on what it asks for, and Versions
// anywhere else.
func startingTab(deps Deps) screen.Tab {
	if dir := workingFolder(deps); dir != "" && composer.HasProject(dir) {
		return screen.Project
	}

	return screen.Versions
}

// workingFolder returns the folder that phpv runs in, or "" when it cannot
// say: the screen names the project of that folder in its header, and a header
// with no project is what a folder with none gets.
func workingFolder(deps Deps) string {
	dir, err := deps.Getwd()
	if err != nil {
		return ""
	}

	return dir
}
