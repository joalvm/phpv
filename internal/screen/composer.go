package screen

import (
	"context"
	"slices"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/screen/list"
)

// composerMsg is what a read of Composer returns: its status, its global
// packages and the lowest PHP that their commands run with, with why each of
// them could not be read whole, and the number of the read that made it.
type composerMsg struct {
	read        int
	status      composer.Status
	statusErr   error
	packages    []composer.GlobalPackage
	packagesErr error

	// floor is the lowest version of PHP, like 8.5.0, or empty for none.
	floor    string
	floorErr error
}

// composerTab is the state of the tab Composer: it reads Composer behind a
// spinner the first time it opens, and again after a change, keeping what it
// had meanwhile.
type composerTab struct {
	background

	keys    composerKeys
	spinner spinner.Model
	list    list.List

	// status, packages and floor are what the last read found, and loaded is
	// true once there is one. failed is true when that read could not read it
	// all.
	status         composer.Status
	packages       []composer.GlobalPackage
	floor          string
	loaded, failed bool

	// states is what Composer says of new versions of the packages, and under
	// what takes the place of the text of the row, as the frame has room for
	// it.
	states composerStates
	under  []string

	// add is the box that adds a global package.
	add composerAdd
}

// newComposerTab returns the state of a tab that has read nothing.
func newComposerTab(opts Options) composerTab {
	return composerTab{
		keys:    newComposerKeys(),
		spinner: spinner.New(),
		list:    list.New(list.Options{Translator: opts.Translator, Color: opts.Color, Search: true}),
	}
}

// startComposer starts a read when the tab is open and due, in the
// background: the spinner turns, and what it finds comes back as a message.
// Once the tab has read the disk, it asks Composer for new versions.
func (m Model) startComposer() (Model, tea.Cmd) {
	switch {
	case m.tab != Composer:
		return m, nil
	case !m.composer.due():
		return m.startStates()
	}

	ctx := m.composer.begin(m.ctx)

	return m, tea.Batch(m.composer.spinner.Tick, m.readComposer(ctx, m.composer.read))
}

// readComposer reads Composer and its global packages.
func (m Model) readComposer(ctx context.Context, read int) tea.Cmd {
	return func() tea.Msg {
		msg := composerMsg{read: read}
		msg.status, msg.statusErr = m.opts.Composer.Status(ctx)
		msg.packages, msg.packagesErr = m.opts.Composer.GlobalInstalled()

		floor, found, err := m.opts.Composer.GlobalFloor()
		if found {
			msg.floor = floor.String()
		}

		msg.floorErr = err

		return msg
	}
}

// gotComposer takes what a read found, unless the read was left behind. The
// tab shows what could be read, and a message says why the rest could not.
func (m Model) gotComposer(msg composerMsg) Model {
	if !m.composer.ends(msg.read) {
		return m
	}

	m.composer.status, m.composer.packages = msg.status, msg.packages
	m.composer.floor = msg.floor
	m.composer.loaded = true
	m.composer.failed = msg.statusErr != nil || msg.packagesErr != nil || msg.floorErr != nil

	return m.explained(msg.statusErr).explained(msg.packagesErr).explained(msg.floorErr)
}

// tickComposer turns the spinner of the tab while it has nothing else to show,
// or while Composer looks for new versions.
func (m Model) tickComposer(msg spinner.TickMsg) (Model, tea.Cmd) {
	first := m.composer.reading && !m.composer.loaded
	if !first && !m.composer.states.reading && !m.composer.add.pending {
		return m, nil
	}

	var cmd tea.Cmd

	m.composer.spinner, cmd = m.composer.spinner.Update(msg)

	return m, cmd
}

// fitComposer gives the list of the tab the room that the frame leaves it, and
// its rows as they are now. A message takes the place of the text of the row,
// and so do what Composer does and the warning of an old PHP, which go when the
// list would have no room left. The box of a new global package goes under the
// list instead of all that.
func (m Model) fitComposer(width, room int) Model {
	switch {
	case !m.composer.loaded:
		return m
	case m.composer.add.open:
		return m.fitAdd(width, room)
	}

	under := m.workingLines()
	if under == nil {
		under = m.platformLines()
	}

	if room-len(under) < fewestComposerLines {
		under = nil
	}

	m.composer.under = under
	hidden := m.hidesText() || len(under) > 0
	m.composer.list = m.composer.list.Resize(width, room-len(under)).HideText(hidden).Blur(false)
	m.composer.list = m.composer.list.SetContent(m.composerContent())

	return m
}

// composerBody returns the rows of the tab: the spinner while the first read
// runs, and the list after it.
func (m Model) composerBody() []string {
	switch {
	case m.composer.loaded:
		return slices.Concat(m.composer.list.View(), m.composer.under)
	case m.composer.reading:
		return []string{indentation + m.composer.spinner.View() + " " + m.text("screen.loading_composer")}
	}

	return nil
}
