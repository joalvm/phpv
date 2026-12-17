// Package matrix is the body of the Extensions and Settings tabs of the full
// screen: a grid that shows every layer side by side, with its cursor, its
// filter and the changes that wait for ctrl+s. It is a child of the screen,
// which draws the frame and owns the tabs and the quit. It reads and changes
// the layers only through phpini, and every read and write runs as a
// tea.Cmd.
package matrix

import (
	"context"
	"fmt"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// Face is one of the two tabs that the matrix is the body of.
type Face int

// The tabs of the matrix.
const (
	Extensions Face = iota
	Settings
)

// defaultSize is the size the matrix draws at until the screen gives it
// its own.
const (
	defaultWidth  = 80
	defaultHeight = 24
)

// Options is what the matrix runs on.
type Options struct {
	// Service reads and changes the layers.
	Service *phpini.Service

	// Translator gives every text of the matrix in the user's language.
	Translator *i18n.Translator

	// Color paints the cells in the tone of their state. Without it the
	// matrix holds no color, and its marks stay.
	Color bool

	// Force lets a change overwrite a php.ini that someone edited by hand.
	Force bool
}

// cellKey names one cell that the user changed: its tab, its layer, which
// is "global" or the minor version, and the extension or directive.
type cellKey struct {
	face  Face
	layer string
	name  string
}

// Model is the state of the matrix. Bubble Tea passes it by value, so each
// update works on its own copy; the map of pending changes is shared on
// purpose and is changed by the update that owns the copy.
type Model struct {
	ctx  context.Context
	opts Options
	keys keyMap

	spinner spinner.Model
	width   int
	height  int

	face Face

	// loaded is true once the layers have been read, and the matrices
	// hold what was read. Until then, err is why the last read failed, and
	// due is true when the matrix has to read again.
	loaded     bool
	err        error
	due        bool
	extensions phpini.ExtensionMatrix
	settings   phpini.SettingMatrix

	// project is what the screen told of the project of the folder.
	project Project

	// positions holds the cursor and the scroll of each tab, by tab.
	positions [2]position

	// pending holds the cells that the user changed and no apply has
	// written.
	pending map[cellKey]pendingCell

	// edit is the text input over a cell of Settings, when one is open.
	edit editor

	// applying is true from ctrl+s until the layers are read again, and
	// the spinner turns meanwhile. written is true from the moment that the
	// pending changes are in the layers, so none of them waits any more.
	applying, written bool

	// notice is what the last update has to tell the screen, which Update
	// sends as a message and clears.
	notice *NoticeMsg

	// changed is true when the last update wrote something, which Update
	// tells the screen as a ChangedMsg and clears.
	changed bool
}

// New returns the matrix on the Extensions tab. It reads the layers when
// the screen runs its Init and, until then, shows a spinner.
func New(ctx context.Context, opts Options) Model {
	return Model{
		ctx:     ctx,
		opts:    opts,
		keys:    newKeyMap(),
		spinner: spinner.New(),
		width:   defaultWidth,
		height:  defaultHeight,
		pending: map[cellKey]pendingCell{},
		edit:    newEditor(),

		positions: [2]position{{search: newSearch()}, {search: newSearch()}},
	}
}

// Init starts the spinner and reads every layer.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.load(false))
}

// Show returns the matrix on the tab face. One whose layers could not be read
// is due for another read, which Start begins: the user may have just fixed
// what stopped it.
func (m Model) Show(face Face) Model {
	m.face = face

	if m.err != nil {
		m.err, m.due = nil, true
	}

	return m.fit()
}

// Start begins the read that the matrix is due for, if it is.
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

// Resize returns the matrix drawn in a room of width by height cells: the
// room that the screen leaves it between its tabs and its footer.
func (m Model) Resize(width, height int) Model {
	m.width, m.height = width, height

	return m.fit()
}

// Typing reports whether the user types in a cell or in a filter, which
// takes every key.
func (m Model) Typing() bool {
	return m.edit.open || m.position().search.typing
}

// Busy reports whether the changes are being applied, or the layers read
// again after it.
func (m Model) Busy() bool {
	return m.applying
}

// Pending returns how many cells hold a change that no apply has written.
func (m Model) Pending() int {
	if m.written {
		return 0
	}

	return len(m.pending)
}

// load reads the extensions and the settings of every installed version,
// which runs each PHP once. With keep, the read leaves the pending changes as
// they are, and without it they clear, since an apply wrote them.
func (m Model) load(keep bool) tea.Cmd {
	return func() tea.Msg {
		extensions, err := m.opts.Service.ExtensionMatrix("")
		if err != nil {
			return loadedMsg{err: fmt.Errorf("read the extensions: %w", err), keep: keep}
		}

		settings, err := m.opts.Service.SettingMatrix(m.ctx, phpini.SettingMatrixRequest{})
		if err != nil {
			return loadedMsg{err: fmt.Errorf("read the settings: %w", err), keep: keep}
		}

		return loadedMsg{extensions: extensions, settings: settings, keep: keep}
	}
}
