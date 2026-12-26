package matrix

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
)

// Update applies a message: a key, a paste, a tick of the spinner, or the
// result of reading the layers or of applying the changes. What the user
// must be told comes back as a NoticeMsg in the command, and an error that
// leaves the matrix with no layers as a FailedMsg. An apply that wrote
// something comes back as a ChangedMsg.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	next, cmd := m.update(msg)

	if note := next.notice; note != nil {
		next.notice = nil
		cmd = tea.Batch(cmd, func() tea.Msg { return *note })
	}

	if next.changed {
		next.changed = false
		cmd = tea.Batch(cmd, func() tea.Msg { return ChangedMsg{} })
	}

	return next, cmd
}

// update applies msg to the matrix, and leaves in it the notice for the
// screen, if there is one, and whether it wrote something.
func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		return m.tick(msg)
	case loadedMsg:
		return m.read(msg)
	case AppliedMsg:
		return m.applied(msg)
	case tea.KeyPressMsg:
		return m.press(msg)
	case tea.PasteMsg:
		return m.pasted(msg).fit(), nil
	}

	return m, nil
}

// tick turns the spinner, while the layers are being read or the changes
// applied.
func (m Model) tick(msg spinner.TickMsg) (Model, tea.Cmd) {
	if m.err != nil || (m.loaded && !m.applying) {
		return m, nil
	}

	var cmd tea.Cmd

	m.spinner, cmd = m.spinner.Update(msg)

	return m, cmd
}

// read takes the layers that were read. An error is a notice, or what the tabs
// show when the matrix has no layers yet. After an apply, which wrote every
// pending change, the pending changes clear. After a reload that keeps them,
// the ones that have nothing to change any more drop, and an apply that began
// meanwhile goes on. The cursor stays on its row and on its version.
func (m Model) read(msg loadedMsg) (Model, tea.Cmd) {
	if !msg.keep {
		m.applying, m.written = false, false

		clear(m.pending)
	}

	switch {
	case msg.err != nil && !m.loaded:
		m.err = msg.err

		return m, func() tea.Msg { return FailedMsg{Err: msg.err} }
	case msg.err != nil:
		return m.failure(msg.err).fit(), nil
	}

	places := m.places()

	m.loaded, m.err = true, nil
	m.extensions = msg.extensions
	m.settings = inOrder(msg.settings)

	if msg.keep {
		m = m.dropRemoved().dropSaved()
	}

	return m.returned(places).fit(), nil
}

// press applies a key. While the user edits a cell or types a filter, every
// key belongs to that. While the changes apply, only the keys that move do
// anything, and none does without layers.
func (m Model) press(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case m.err != nil, m.applying && !m.Moves(msg):
		return m, nil
	case m.edit.open:
		return m.edited(msg).fit(), nil
	case m.position().search.typing:
		return m.pressInSearch(msg), nil
	case key.Matches(msg, m.keys.apply):
		return m.startApply(false)
	}

	return m.command(msg).fit(), nil
}

// command applies a key that is no part of a filter being typed.
func (m Model) command(msg tea.KeyPressMsg) Model {
	switch {
	case key.Matches(msg, m.keys.esc):
		m = m.escape()
	case key.Matches(msg, m.keys.space):
		m = m.cycle()
	case key.Matches(msg, m.keys.enter):
		m = m.editCell()
	case key.Matches(msg, m.keys.inherit):
		m = m.inheritCell()
	case key.Matches(msg, m.keys.search):
		m = m.openSearch()
	default:
		m = m.navigate(msg)
	}

	return m
}

// escape closes the filter of the tab when it has one, and otherwise drops
// every pending change of both tabs.
func (m Model) escape() Model {
	pos := m.positions[m.face]

	if pos.search.active() {
		pos.search, pos.row, pos.top = pos.search.clear(), 0, 0
		m.positions[m.face] = pos

		return m
	}

	clear(m.pending)

	return m
}
