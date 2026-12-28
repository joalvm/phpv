package screen

import (
	"context"
	"errors"
	"slices"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/screen/list"
	"github.com/joalvm/phpv/internal/screen/window"
	"github.com/joalvm/phpv/internal/versions"
)

// overviewMsg is what a read of the versions returns: what it found or the
// error that stopped it, and the number of the read that made it.
type overviewMsg struct {
	read     int
	overview versions.Overview
	err      error
}

// versionsTab is the state of the tab Versions: it reads the versions behind
// a spinner the first time it opens, and again after a change, keeping what it
// had meanwhile.
type versionsTab struct {
	background

	keys    versionsKeys
	spinner spinner.Model
	list    list.List

	// overview is what the last read found, and loaded is true once there is
	// one. Until then, err is why the last read failed.
	overview versions.Overview
	loaded   bool
	err      error
}

// newVersionsTab returns the state of a tab that has read nothing.
func newVersionsTab(opts Options) versionsTab {
	return versionsTab{
		keys:    newVersionsKeys(),
		spinner: spinner.New(),
		list:    list.New(list.Options{Translator: opts.Translator, Color: opts.Color}),
	}
}

// waiting reports whether the tab has nothing to show but the spinner: the
// first read runs.
func (v versionsTab) waiting() bool {
	return v.reading && !v.loaded
}

// current returns the version of the cursor, and false when there is none.
func (v versionsTab) current() (versions.Version, bool) {
	row, onRow := v.list.Current()
	if !onRow {
		return versions.Version{}, false
	}

	at := slices.IndexFunc(v.overview.Versions, func(version versions.Version) bool { return version.Minor == row.ID })
	if at < 0 {
		return versions.Version{}, false
	}

	return v.overview.Versions[at], true
}

// startVersions starts a read when the tab is open and due, in the
// background: the spinner turns, and what it finds comes back as a message. A
// read that the user leaves for another tab goes on, so the tab shows its rows
// when the user comes back.
func (m Model) startVersions() (Model, tea.Cmd) {
	if m.tab != Versions || !m.versions.due() {
		return m, nil
	}

	ctx := m.versions.begin(m.ctx)
	m.versions.err = nil

	return m, tea.Batch(m.versions.spinner.Tick, m.readVersions(ctx, m.versions.read))
}

// readVersions reads the versions.
func (m Model) readVersions(ctx context.Context, read int) tea.Cmd {
	return func() tea.Msg {
		overview, err := m.opts.Versions.Overview(ctx)

		return overviewMsg{read: read, overview: overview, err: err}
	}
}

// overviewed takes what a read found, unless the read was left behind. When
// something could not be read, a message says why, or the tab itself when it
// has no list yet.
func (m Model) overviewed(msg overviewMsg) Model {
	v := m.versions
	if !v.ends(msg.read) {
		return m
	}

	switch {
	case msg.err == nil:
		v.overview, v.loaded = msg.overview, true
		m.versions = v

		return m.explained(msg.overview.Unread)
	case v.loaded:
		m.versions = v

		return m.explained(msg.err)
	}

	v.err = msg.err
	m.versions = v

	return m
}

// explained tells err, once the message that is on the screen goes away: it may
// be the result of the change that made the tab read. A read that was canceled
// tells nothing.
func (m Model) explained(err error) Model {
	if err != nil && !errors.Is(err, context.Canceled) {
		m = m.later(&window.Notice{Say: window.NoticeMsg{Err: err}})
	}

	return m
}

// tickVersions turns the spinner of the tab while it has nothing else to show.
func (m Model) tickVersions(msg spinner.TickMsg) (Model, tea.Cmd) {
	if !m.versions.waiting() {
		return m, nil
	}

	var cmd tea.Cmd

	m.versions.spinner, cmd = m.versions.spinner.Update(msg)

	return m, cmd
}

// fitVersions gives the list of the tab the room that the frame leaves it, and
// its rows as they are now. A message takes the place of the text of the row.
func (m Model) fitVersions(width, room int) Model {
	if !m.versions.loaded {
		return m
	}

	m.versions.list = m.versions.list.Resize(width, room).HideText(m.hidesText())
	m.versions.list = m.versions.list.SetContent(m.versionsContent())

	return m
}

// versionsBody returns the rows of the tab: the spinner while the first read
// runs, its error when it failed, and the list otherwise.
func (m Model) versionsBody() []string {
	v := m.versions

	switch {
	case v.waiting():
		return []string{indentation + v.spinner.View() + " " + m.text("screen.loading_versions")}
	case v.err != nil:
		return m.problemLines(v.err)
	case !v.loaded:
		return nil
	}

	return v.list.View()
}
