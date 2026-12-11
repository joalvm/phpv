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
	case tea.InterruptMsg:
		return m, tea.Quit
	case spinner.TickMsg:
		return m.tick(msg)
	case loadedMsg:
		return m.read(msg)
	case tea.KeyPressMsg:
		return m.press(msg)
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

	return m, nil
}

// press applies a key. ctrl+c quits at once, and q quits too, after asking
// when changes are pending; any other key cancels that question.
func (m model) press(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.quitNow):
		return m, tea.Quit
	case key.Matches(msg, m.keys.quit):
		return m.quit()
	}

	m.confirmQuit = false

	switch {
	case key.Matches(msg, m.keys.help):
		m.showHelp = !m.showHelp
	case key.Matches(msg, m.keys.esc):
		m = m.escape()
	case key.Matches(msg, m.keys.tab):
		m.tab = m.otherTab()
	}

	return m, nil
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

// escape closes the list of keys when it is open, and otherwise drops
// every pending change.
func (m model) escape() model {
	if m.showHelp {
		m.showHelp = false

		return m
	}

	clear(m.pending)

	return m
}

// otherTab returns the tab that the current one is not.
func (m model) otherTab() tab {
	if m.tab == tabExtensions {
		return tabSettings
	}

	return tabExtensions
}
