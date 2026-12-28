// Package config is the body of the tabs Extensions and Settings of the full
// screen: what every installed PHP has, with what each one uses and what it
// is, for every version at once or for one. It is a child of the screen, which
// draws the frame and owns the tabs and the quit. It reads and changes the
// layers only through phpini, and every read runs as a tea.Cmd.
package config

import (
	"context"
	"fmt"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpmanual"
	"github.com/joalvm/phpv/internal/screen/list"
)

// Face is one of the two tabs.
type Face int

// The tabs, and how many there are.
const (
	Extensions Face = iota
	Settings

	faces
)

// defaultWidth and defaultHeight are the size that the tabs draw at until the
// screen gives them their own.
const (
	defaultWidth  = 80
	defaultHeight = 24
)

// Options is what the tabs run on.
type Options struct {
	// Service reads and changes the layers.
	Service *phpini.Service

	// Translator gives every text in the user's language.
	Translator *i18n.Translator

	// Color paints the tones. Without it the marks stay.
	Color bool

	// Project, when set, keeps the tabs on one version, for what a project asks
	// of it. Their save keeps out each extension that PHP cannot load, and says
	// nothing when it works: the window of the project tells what it left.
	Project *Project

	// Force writes over each php.ini edited by hand, and keeps a backup of it.
	Force bool
}

// Model is the state of the tabs. Bubble Tea passes it by value.
type Model struct {
	ctx  context.Context
	opts Options
	keys keyMap

	spinner spinner.Model
	width   int
	height  int

	face Face

	// loaded is true once the layers have been read. Until then, err is why
	// the read failed. stale is true when a later read failed, so what shows
	// may be old, and the tabs read again when the user comes back. due is
	// true when Start has to read.
	loaded bool
	err    error
	stale  bool
	due    bool

	// saving is true while the changes are saved, until the layers are read
	// again, and hidden while the screen has a message in the place of the
	// text of the row.
	saving bool
	hidden bool

	// behind are the versions whose php.ini the last read found behind the
	// layers, until Warn tells them.
	behind []string

	extensions phpini.LoadedExtensions
	settings   phpini.SettingList
	manual     *phpmanual.Manual

	// scope is the version of the rows of both tabs, or "" for every one.
	scope string

	// lists holds the rows of each tab, with its cursor and its search.
	lists [faces]list.List

	// pending is what is not saved, and edit the value that is being typed.
	pending map[changeKey]change
	edit    editor
}

// New returns the tabs on Extensions. It reads the layers when the screen runs
// its Init and, until then, shows a spinner.
func New(ctx context.Context, opts Options) Model {
	m := Model{ctx: ctx, opts: opts, keys: newKeyMap(), spinner: spinner.New(), edit: newEditor()}

	for face := range m.lists {
		m.lists[face] = list.New(list.Options{
			Translator: opts.Translator, Color: opts.Color, Search: true, Dimmed: opts.Project != nil,
		})
	}

	if opts.Project != nil {
		m.scope, m.pending = opts.Project.Minor, m.proposals()
	}

	return m.Resize(defaultWidth, defaultHeight)
}

// Init starts the spinner and reads every layer.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.load())
}

// Reload returns the command that reads the layers again, for the screen to
// run after a change that touches a version. What the tabs show stays until
// the read ends.
func (m Model) Reload() tea.Cmd {
	return m.load()
}

// Show returns the tabs on face, as the user comes to one. When the last read
// failed, they are due for another, which Start begins: the user may have just
// fixed what stopped it.
func (m Model) Show(face Face) Model {
	m.face = face

	if m.err != nil || m.stale {
		m.err, m.stale, m.due = nil, false, true
	}

	return m
}

// Start begins the read that the tabs are due for, if they are.
func (m Model) Start() (Model, tea.Cmd) {
	if !m.due {
		return m, nil
	}

	m.due = false

	return m, m.Init()
}

// Err returns why the layers could not be read, or nil when they were or a
// read runs.
func (m Model) Err() error {
	return m.err
}

// Resize returns the tabs drawn in a room of width by height cells: the room
// that the screen leaves between its tabs and its footer.
func (m Model) Resize(width, height int) Model {
	m.width, m.height = width, height

	return m.fit()
}

// HideText returns the tabs without the text of the row of the cursor, when
// hidden says so: the screen shows a message in its place.
func (m Model) HideText(hidden bool) Model {
	m.hidden = hidden

	return m.fit()
}

// fit gives the lists their room: the one of the tabs under the line of the
// scope, when there is one, and, while a save runs, over the line that says so
// and the empty one before it, in which case the text of the row is hidden too.
func (m Model) fit() Model {
	rows := m.height
	if m.opts.Project == nil {
		rows--
	}

	if m.saving {
		rows -= 2
	}

	for face := range m.lists {
		m.lists[face] = m.lists[face].Resize(m.width, rows).HideText(m.hidden || m.saving)
	}

	return m
}

// Typing reports whether the user types a value or the search, which take
// every key.
func (m Model) Typing() bool {
	return m.edit.open || m.lists[m.face].Typing()
}

// Editing reports whether the user types the value of a directive.
func (m Model) Editing() bool {
	return m.edit.open
}

// load reads the extensions and the settings of every installed version,
// which runs each PHP once, which of their php.ini are behind, and the manual
// in the language of the screen.
func (m Model) load() tea.Cmd {
	ctx, service, language := m.ctx, m.opts.Service, m.opts.Translator.Language()

	return func() tea.Msg {
		extensions, err := service.LoadedExtensions(ctx, "")
		if err != nil {
			return LoadedMsg{Err: fmt.Errorf("read the extensions: %w", err)}
		}

		settings, err := service.SettingList(ctx, "")
		if err != nil {
			return LoadedMsg{Err: fmt.Errorf("read the settings: %w", err)}
		}

		behind, err := service.Stale(extensions.Versions)
		if err != nil {
			return LoadedMsg{Err: fmt.Errorf("check the php.ini files: %w", err)}
		}

		manual, err := phpmanual.Open(string(language))
		if err != nil {
			return LoadedMsg{Err: fmt.Errorf("read the manual: %w", err)}
		}

		return LoadedMsg{Extensions: extensions, Settings: settings, Manual: manual, Behind: behind}
	}
}
