package screen

import (
	"context"
	"errors"
	"slices"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/screen/matrix"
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
	keys    versionsKeys
	spinner spinner.Model

	// read numbers the reads, so the result of one that was left behind is
	// not taken for the one that runs.
	read int

	// started is true once a read has started, and reading while one runs.
	started, reading bool

	// stale is true when a change touched what the tab shows after the last
	// read started.
	stale bool

	// cancel ends the read that runs.
	cancel context.CancelFunc

	// overview is what the last read found, and loaded is true once there is
	// one. Until then, err is why the last read failed.
	overview versions.Overview
	loaded   bool
	err      error

	// cursor is the row of the cursor among the rows that show, and Composer
	// after them. top is the first item, row or line of the hidden ones, that
	// the tab shows when they do not all fit in room rows.
	cursor, top, room int

	// window is how many of the items show, and box tells whether the box fits
	// under them.
	window int
	box    bool

	// all shows the versions that PHP no longer supports and that are not
	// installed.
	all bool
}

// newVersionsTab returns the state of a tab that has read nothing.
func newVersionsTab() versionsTab {
	return versionsTab{keys: newVersionsKeys(), spinner: spinner.New()}
}

// due reports whether the tab has to read: it has not, or a change touched
// what it shows since it did, and no read runs.
func (v versionsTab) due() bool {
	return !v.reading && (!v.started || v.stale)
}

// abandon drops the read that runs, if one does, and leaves the tab due for
// another.
func (v versionsTab) abandon() versionsTab {
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}

	v.reading = false
	v.stale = true

	return v
}

// waiting reports whether the tab has nothing to show but the spinner: the
// first read runs.
func (v versionsTab) waiting() bool {
	return v.reading && !v.loaded
}

// shown returns the versions that the tab lists, newest first: the installed
// ones, and the published ones that PHP still supports, or every one when the
// user asked for them.
func (v versionsTab) shown() []versions.Version {
	return slices.DeleteFunc(slices.Clone(v.overview.Versions), func(version versions.Version) bool {
		return !v.all && !version.Installed && version.Support == phpbuild.SupportEOL
	})
}

// hidden returns how many versions the tab leaves out.
func (v versionsTab) hidden() int {
	return len(v.overview.Versions) - len(v.shown())
}

// items returns how many things scroll: the versions that show, and the line
// of the hidden ones when there is one.
func (v versionsTab) items() int {
	if v.hidden() > 0 {
		return len(v.shown()) + 1
	}

	return len(v.shown())
}

// onComposer reports whether the cursor is on the line of Composer.
func (v versionsTab) onComposer() bool {
	return v.cursor >= len(v.shown())
}

// current returns the version of the cursor, and false when the cursor is on
// Composer or there is no version.
func (v versionsTab) current() (versions.Version, bool) {
	shown := v.shown()
	if v.cursor < 0 || v.cursor >= len(shown) {
		return versions.Version{}, false
	}

	return shown[v.cursor], true
}

// startVersions starts a read when the tab is open and due, in the
// background: the spinner turns, and what it finds comes back as a message. A
// read that the user leaves for another tab goes on, so the tab shows its rows
// when the user comes back.
func (m Model) startVersions() (Model, tea.Cmd) {
	v := m.versions
	if m.tab != Versions || !v.due() {
		return m, nil
	}

	ctx, cancel := context.WithCancel(m.ctx)

	v.read++
	v.started, v.reading, v.stale = true, true, false
	v.cancel, v.err = cancel, nil
	m.versions = v

	return m, tea.Batch(v.spinner.Tick, m.readVersions(ctx, v.read))
}

// readVersions reads the versions and Composer.
func (m Model) readVersions(ctx context.Context, read int) tea.Cmd {
	return func() tea.Msg {
		overview, err := m.opts.Versions.Overview(ctx)

		return overviewMsg{read: read, overview: overview, err: err}
	}
}

// overviewed takes what a read found, unless the read was left behind. The
// cursor stays on its version, whatever the new list is. When something could
// not be read, a message says why, or the tab itself when it has no list yet.
func (m Model) overviewed(msg overviewMsg) Model {
	v := m.versions
	if !v.reading || msg.read != v.read {
		return m
	}

	v.cancel()
	v.cancel, v.reading = nil, false

	switch {
	case msg.err == nil:
		m.versions = v.took(msg.overview)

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
		m = m.later(&notice{say: matrix.NoticeMsg{Err: err}})
	}

	return m
}

// took returns v with overview as what it lists, and the cursor on the row that
// it was on: a version, or Composer.
func (v versionsTab) took(overview versions.Overview) versionsTab {
	version, onVersion := v.current()
	onComposer := v.loaded && v.onComposer()
	v.overview, v.loaded = overview, true

	switch {
	case onVersion:
		v = v.moveTo(version.Minor)
	case onComposer:
		v.cursor = len(v.shown())
	}

	return v
}

// moveTo puts the cursor on the version minor, or on the last version that
// shows when it does not.
func (v versionsTab) moveTo(minor string) versionsTab {
	shown := v.shown()

	v.cursor = slices.IndexFunc(shown, func(version versions.Version) bool { return version.Minor == minor })
	if v.cursor < 0 {
		v.cursor = max(len(shown)-1, 0)
	}

	return v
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
