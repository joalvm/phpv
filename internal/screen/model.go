// Package screen is the full screen of phpv: one terminal screen with a tab
// for each thing that phpv does, a header that says which PHP is active, and a
// footer with the keys of the tab. It draws the frame and owns the keys that
// every tab shares, and each tab is a child model that it gives its room and
// its keys. It calls the use cases of each feature and never writes a file
// itself. It reads nothing of the folder that it runs in, so it is the same in
// every one.
package screen

import (
	"context"
	"fmt"
	"io"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/screen/config"
	"github.com/joalvm/phpv/internal/screen/window"
	"github.com/joalvm/phpv/internal/versions"
)

// Tab is one of the tabs of the screen, in the order that the screen draws
// them and that the numbers 1 to 5 open them.
type Tab int

// The tabs of the screen.
const (
	Versions Tab = iota
	Extensions
	Settings
	Composer
	Diagnosis
)

// tabCount is how many tabs the screen has.
const tabCount = int(Diagnosis) + 1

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

	// Versions tells the header which PHP is active.
	Versions *versions.Service

	// Composer reads composer.phar and its global packages for its tab.
	Composer *composer.Service

	// Doctor checks the machine for the tab of diagnosis.
	Doctor Doctor

	// Translator gives every text of the screen in the user's language.
	Translator *i18n.Translator

	// Errors maps an error to the message and the hint that the command
	// line prints for it.
	Errors console.Table

	// Stdin and Stdout are the terminal the screen draws on and reads keys
	// from.
	Stdin  io.Reader
	Stdout io.Writer

	// Color paints the screen in the tones of its states. Without it the
	// screen holds no color, and its marks stay.
	Color bool

	// Feed carries the progress of the downloads to the row that a change runs
	// on. The services report to it, and the screen takes it from there; the
	// screen has one of its own when there is none, and then its rows show the
	// spinner and no bar.
	Feed *Feed

	// Pause returns msg once d has passed, for what waits until the user stops
	// typing. The screen waits with a timer when there is none.
	Pause func(d time.Duration, msg tea.Msg) tea.Cmd
}

// Model is the state of the screen. Bubble Tea passes it by value, so each
// update works on its own copy.
type Model struct {
	ctx  context.Context
	opts Options
	keys keyMap

	width  int
	height int

	tab Tab

	// help is the list of keys that ? opens.
	help window.Help

	// config is the body of Extensions and Settings, and holds the changes of
	// both that are not saved.
	config config.Model

	// diagnosis is the body of Diagnosis, and holds the report that the
	// doctor gave.
	diagnosis diagnosis

	// versions is the body of Versions, and holds the versions that it read.
	versions versionsTab

	// composer is the body of Composer, and holds what it read.
	composer composerTab

	// work is the change that runs in the background, if one does.
	work work

	// header is what the header says, once it has been read.
	header headerMsg

	// strip is the message or the question above the footer, if any, and the
	// messages that wait until it goes away.
	strip window.Strip

	// leaving is true when the user said to quit and the screen waits for the
	// change that runs to end.
	leaving bool
}

// New returns the model of the screen, open on Versions. It reads what its
// tabs and its header show when it starts.
func New(ctx context.Context, opts Options) Model {
	if opts.Feed == nil {
		opts.Feed = &Feed{}
	}

	if opts.Pause == nil {
		opts.Pause = wait
	}

	m := Model{
		ctx:       ctx,
		opts:      opts,
		keys:      newKeyMap(),
		width:     defaultWidth,
		height:    defaultHeight,
		diagnosis: newDiagnosis(),
		versions:  newVersionsTab(opts),
		composer:  newComposerTab(opts),
		config: config.New(ctx, config.Options{
			Service:    opts.Service,
			Translator: opts.Translator,
			Color:      opts.Color,
		}),
	}

	return m.fit()
}

// Init reads the layers and the header.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.config.Init(), m.readHeader())
}

// Run opens the screen on opts.Stdout and returns when the user quits, or when
// ctx ends. A read of the doctor that still runs then is ended too, and a change
// that runs is stopped and waited for. Run returns only the error of the
// terminal program: what the screen cannot read, its tabs say.
func Run(ctx context.Context, opts Options) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	programOpts := []tea.ProgramOption{tea.WithContext(ctx), tea.WithInput(opts.Stdin), tea.WithOutput(opts.Stdout)}
	if !opts.Color {
		programOpts = append(programOpts, tea.WithColorProfile(colorprofile.Ascii))
	}

	final, err := tea.NewProgram(New(ctx, opts), programOpts...).Run()

	// A change that still runs when the screen ends is stopped and waited for,
	// so it leaves nothing half done.
	last, ok := final.(Model)
	if ok {
		last.work.Stop()
	}

	if err != nil {
		return fmt.Errorf("run the screen: %w", err)
	}

	if !ok {
		return fmt.Errorf("run the screen: the last model is a %T", final)
	}

	return nil
}

// frameWidth is how many columns the frame fills, which are those of a line
// that a command prints.
func (m Model) frameWidth() int {
	return console.LineWidth(m.width)
}

// text returns the text of key in the user's language.
func (m Model) text(key string, args ...any) string {
	return m.opts.Translator.Text(key, args...)
}

// look returns how the screen draws what it shares with the window of phpv
// sync.
func (m Model) look() window.Look {
	return window.Look{
		Translator: m.opts.Translator,
		Color:      m.opts.Color,
		Columns:    m.width,
		Errors:     m.opts.Errors,
		Backups:    phpini.PrintBackups,
	}
}

// paint returns text in tone when the screen has color.
func (m Model) paint(tone console.Tone, text string) string {
	return m.look().Paint(tone, text)
}
