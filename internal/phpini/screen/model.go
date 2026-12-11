// Package screen is the phpv config screen: a Bubble Tea program with two
// tabs, Extensions and Settings, that shows every layer side by side. It
// reads and changes the layers only through phpini, and every read and
// write runs as a tea.Cmd.
package screen

import (
	"context"
	"fmt"
	"io"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// tab is one of the two tabs of the screen.
type tab int

const (
	tabExtensions tab = iota
	tabSettings
)

// defaultSize is the size the screen draws at until the terminal says its
// own.
const (
	defaultWidth  = 80
	defaultHeight = 24
)

// Options is what the screen runs on.
type Options struct {
	// Service reads and changes the layers.
	Service *phpini.Service

	// Translator gives every text of the screen in the user's language.
	Translator *i18n.Translator

	// Errors maps an error of a change to the message and the hint that
	// the command line prints for it.
	Errors console.Table

	// Stdin and Stdout are the terminal the screen draws on and reads
	// keys from.
	Stdin  io.Reader
	Stdout io.Writer

	// Color paints the cells in the tone of their state. Without it the
	// screen holds no color, and its marks stay.
	Color bool

	// Force lets a change overwrite a php.ini that someone edited by hand.
	Force bool
}

// cellKey names one cell that the user changed: its tab, its layer, which
// is "global" or the minor version, and the extension or directive.
type cellKey struct {
	tab   tab
	layer string
	name  string
}

// model is the state of the screen. Bubble Tea passes it by value, so each
// update works on its own copy; the map of pending changes is shared on
// purpose and is changed by the update that owns the copy.
type model struct {
	ctx  context.Context
	opts Options
	keys keyMap

	spinner spinner.Model
	width   int
	height  int

	tab      tab
	showHelp bool

	// loaded is true once the layers have been read, and the matrices
	// hold what was read.
	loaded     bool
	extensions phpini.ExtensionMatrix
	settings   phpini.SettingMatrix

	// positions holds the cursor and the scroll of each tab, by tab.
	positions [2]position

	// pending holds the cells that the user changed and no apply has
	// written.
	pending map[cellKey]pendingCell

	// edit is the text input over a cell of Settings, when one is open.
	edit editor

	// applying is true from ctrl+s until the layers are read again, and
	// the spinner turns meanwhile.
	applying bool

	// confirmQuit is true after q asked to drop the pending changes.
	confirmQuit bool

	// status is the line under the keys that says why a key was refused,
	// or what came of it, until the next key.
	status status

	// err is the error that ended the screen, which Run returns.
	err error
}

// New returns the model of the screen. It reads the layers when it starts
// and, until then, shows a spinner.
func New(ctx context.Context, opts Options) tea.Model {
	return newModel(ctx, opts)
}

func newModel(ctx context.Context, opts Options) model {
	return model{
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
func (m model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.load())
}

// load reads the extensions and the settings of every installed version,
// which runs each PHP once.
func (m model) load() tea.Cmd {
	return func() tea.Msg {
		extensions, err := m.opts.Service.ExtensionMatrix("")
		if err != nil {
			return loadedMsg{err: fmt.Errorf("read the extensions: %w", err)}
		}

		settings, err := m.opts.Service.SettingMatrix(m.ctx, phpini.SettingMatrixRequest{})
		if err != nil {
			return loadedMsg{err: fmt.Errorf("read the settings: %w", err)}
		}

		return loadedMsg{extensions: extensions, settings: settings}
	}
}

// Run opens the screen on opts.Stdout and returns when the user quits, or
// when ctx ends. An error while reading the layers ends the screen and is
// what Run returns.
func Run(ctx context.Context, opts Options) error {
	programOpts := []tea.ProgramOption{tea.WithContext(ctx), tea.WithInput(opts.Stdin), tea.WithOutput(opts.Stdout)}
	if !opts.Color {
		programOpts = append(programOpts, tea.WithColorProfile(colorprofile.Ascii))
	}

	final, err := tea.NewProgram(New(ctx, opts), programOpts...).Run()
	if err != nil {
		return fmt.Errorf("run the screen: %w", err)
	}

	last, ok := final.(model)
	if !ok {
		return fmt.Errorf("run the screen: the last model is a %T", final)
	}

	return last.err
}
