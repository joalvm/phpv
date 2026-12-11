package screen

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
)

// Update applies a message: a key, the size of the terminal, a tick of the
// spinner, or the result of reading the layers.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height

		return m.fit(), nil
	case tea.InterruptMsg:
		return m, tea.Quit
	case spinner.TickMsg:
		return m.tick(msg)
	case loadedMsg:
		return m.read(msg)
	case tea.KeyPressMsg:
		return m.press(msg)
	case tea.PasteMsg:
		return m.pasted(msg).fit(), nil
	}

	return m, nil
}

// tick turns the spinner, while the layers are being read.
func (m model) tick(msg spinner.TickMsg) (tea.Model, tea.Cmd) {
	if m.loaded {
		return m, nil
	}

	var cmd tea.Cmd

	m.spinner, cmd = m.spinner.Update(msg)

	return m, cmd
}

// read takes the layers that were read. An error ends the screen: Run
// returns it, and the command prints it as any other error.
func (m model) read(msg loadedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.err = msg.err

		return m, tea.Quit
	}

	m.loaded = true
	m.extensions = msg.extensions
	m.settings = msg.settings

	return m.fit(), nil
}

// press applies a key. ctrl+c quits at once, and q quits too, after asking
// when changes are pending; any other key cancels that question. While the
// user edits a cell or types a filter, every key but ctrl+c belongs to
// that. The reason of a refusal lasts until the next key.
func (m model) press(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.status = status{}

	switch {
	case key.Matches(msg, m.keys.quitNow):
		return m, tea.Quit
	case m.edit.open:
		return m.edited(msg).fit(), nil
	case m.position().search.typing:
		return m.typed(msg), nil
	case key.Matches(msg, m.keys.quit):
		return m.quit()
	}

	m.confirmQuit = false

	return m.command(msg).fit(), nil
}

// command applies a key that is no question about quitting and no part of
// a filter being typed. While the list of keys is open, only ? and esc
// work, so no key changes what the list hides.
func (m model) command(msg tea.KeyPressMsg) model {
	switch {
	case key.Matches(msg, m.keys.help):
		m.showHelp = !m.showHelp
	case key.Matches(msg, m.keys.esc):
		m = m.escape()
	case m.showHelp:
	case key.Matches(msg, m.keys.tab):
		m.tab = m.otherTab()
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

// quit quits when nothing is pending or the user was already asked, and
// asks in the footer otherwise.
func (m model) quit() (tea.Model, tea.Cmd) {
	if len(m.pending) == 0 || m.confirmQuit {
		return m, tea.Quit
	}

	m.confirmQuit = true

	return m, nil
}

// escape closes the list of keys when it is open, then the filter of the
// tab when it has one, and otherwise drops every pending change of both
// tabs.
func (m model) escape() model {
	pos := m.positions[m.tab]

	switch {
	case m.showHelp:
		m.showHelp = false
	case pos.search.active():
		pos.search, pos.row, pos.top = pos.search.clear(), 0, 0
		m.positions[m.tab] = pos
	default:
		clear(m.pending)
	}

	return m
}

// otherTab returns the tab that the current one is not.
func (m model) otherTab() tab {
	if m.tab == tabExtensions {
		return tabSettings
	}

	return tabExtensions
}
