// Package syncwindow is the window that phpv sync opens on a project: what the
// project asks for and what the active PHP gives it, over the tabs Extensions
// and Settings of that version, and the changes of both until the user saves
// them. A box in their place changes the PHP of the machine.
package syncwindow

import (
	"context"
	"io"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/project"
	"github.com/joalvm/phpv/internal/screen/config"
	"github.com/joalvm/phpv/internal/screen/window"
	"github.com/joalvm/phpv/internal/versions"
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

	// Projects reads the project in Dir again after a change of PHP, and lists
	// the versions of the box of PHP.
	Projects *project.Service
	Dir      string

	// Versions changes the PHP of the machine, and Feed carries the progress of
	// its downloads to the row of the box, or is nil.
	Versions *versions.Service
	Feed     *window.Feed

	// Translator gives every text in the user's language.
	Translator *i18n.Translator

	// Errors maps an error to the message and the hint that the command line
	// prints for it.
	Errors console.Table

	// Color paints the tones. Without it the marks stay.
	Color bool

	// Force writes over a php.ini edited by hand without asking.
	Force bool

	// Stdin and Stdout are the terminal that Run draws on.
	Stdin  io.Reader
	Stdout io.Writer
}

// Model is the state of the window. Bubble Tea passes it by value.
type Model struct {
	ctx  context.Context
	opts Options
	keys keyMap

	// report is the project compared with the active PHP, and told says that
	// the window told its warnings.
	report project.Report
	told   bool

	width, height int

	// tab is the open tab, and config the body of both, with their changes.
	tab    config.Face
	config config.Model

	// help is the list of keys that ? opens.
	help window.Help

	// strip is the message above the footer, if any, and the ones that wait.
	strip window.Strip

	// box is the box of PHP, and saving the save that runs, whose outcome saved
	// gets.
	box    phpBox
	saving window.Work
	saved  *savedRun

	// last is why the last change failed, if it did, and failed why the window
	// could not go on.
	last   error
	failed error
}

// New returns the window on the tab Extensions, or with the box of PHP open
// when the PHP of the machine does not meet the project or there is none. It
// reads the layers when it starts and, until then, shows a spinner.
func New(ctx context.Context, opts Options) Model {
	m := Model{ctx: ctx, opts: opts, keys: newKeyMap(), report: opts.Report, width: defaultWidth, height: defaultHeight}
	m.config = m.lists()

	if php := opts.Report.PHP; php.Minor == "" || (php.Meets != nil && !*php.Meets) {
		m.box.open, m.box.byItself, m.box.reading = true, true, true
		m.box.spinner = spinner.New()
	}

	return m.fit()
}

// lists returns the tabs of the PHP of the report, which read the layers when
// they start.
func (m Model) lists() config.Model {
	return config.New(m.ctx, config.Options{
		Service:    m.opts.Config,
		Translator: m.opts.Translator,
		Color:      m.opts.Color,
		Project:    &config.Project{Minor: m.report.PHP.Minor, Asked: asked(m.opts.Translator, m.report)},
		Force:      m.opts.Force,
	})
}

// Init reads the layers, and the published versions when the box of PHP opened
// by itself.
func (m Model) Init() tea.Cmd {
	if !m.box.open {
		return m.config.Init()
	}

	return tea.Batch(m.config.Init(), m.readReleases(), m.box.spinner.Tick)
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
