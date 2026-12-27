// Package syncwindow is the window that phpv sync opens on a project: what the
// project asks for and what the active PHP gives it, over the tabs Extensions
// and Settings of that version, and the changes of both until the user saves
// them.
package syncwindow

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/project"
	"github.com/joalvm/phpv/internal/screen/config"
	"github.com/joalvm/phpv/internal/screen/window"
)

// The size that the window draws at until the terminal says its own.
const (
	defaultWidth  = 80
	defaultHeight = 24
)

// Options is what the window runs on.
type Options struct {
	// Config reads and changes the layers.
	Config *phpini.Service

	// Report is the project compared with the active PHP, before anything is
	// turned on.
	Report project.Report

	// Translator gives every text in the user's language.
	Translator *i18n.Translator

	// Errors maps an error to the message and the hint that the command line
	// prints for it.
	Errors console.Table

	// Color paints the tones. Without it the marks stay.
	Color bool
}

// Model is the state of the window. Bubble Tea passes it by value.
type Model struct {
	opts Options
	keys keyMap

	width, height int

	// tab is the open tab, and config the body of both, with their changes.
	tab    config.Face
	config config.Model

	// help is the list of keys that ? opens.
	help window.Help

	// strip is the message above the footer, if any, and the ones that wait.
	strip window.Strip
}

// New returns the window on the tab Extensions. It reads the layers when it
// starts and, until then, shows a spinner.
func New(ctx context.Context, opts Options) Model {
	m := Model{opts: opts, keys: newKeyMap(), width: defaultWidth, height: defaultHeight}
	m.config = config.New(ctx, config.Options{
		Service:    opts.Config,
		Translator: opts.Translator,
		Color:      opts.Color,
		Project:    &config.Project{Minor: opts.Report.PHP.Minor, Asked: asked(opts.Translator, opts.Report)},
	})

	return m.fit()
}

// Init reads the layers.
func (m Model) Init() tea.Cmd {
	return m.config.Init()
}

// look returns how the window draws what it shares with the full screen.
func (m Model) look() window.Look {
	return window.Look{
		Translator: m.opts.Translator,
		Color:      m.opts.Color,
		Columns:    m.width,
		Errors:     m.opts.Errors,
		Backups:    phpini.PrintBackups,
	}
}

// text returns the text of key in the user's language.
func (m Model) text(key string, args ...any) string {
	return m.opts.Translator.Text(key, args...)
}
