package config

import (
	"context"
	"errors"
	"slices"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
)

// Update applies a message: a key, a paste, a tick of the spinner or the
// result of a read. What the user must be told comes back as a NoticeMsg in
// the command, and a read that leaves the tabs with nothing as a FailedMsg.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		return m.tick(msg)
	case loadedMsg:
		return m.read(msg)
	case tea.KeyPressMsg:
		return m.press(msg), nil
	case tea.PasteMsg:
		return m.paste(msg), nil
	}

	return m, nil
}

// tick turns the spinner, while the layers are read for the first time.
func (m Model) tick(msg spinner.TickMsg) (Model, tea.Cmd) {
	if m.err != nil || m.loaded {
		return m, nil
	}

	var cmd tea.Cmd

	m.spinner, cmd = m.spinner.Update(msg)

	return m, cmd
}

// read takes what the layers gave. A failure with nothing to show is what the
// tabs show in place of their rows; with rows to show it is a notice, and the
// tabs read again when the user comes back. The chosen version stays while it
// is installed.
func (m Model) read(msg loadedMsg) (Model, tea.Cmd) {
	switch {
	case msg.err != nil && !m.loaded:
		m.err = msg.err

		return m, func() tea.Msg { return FailedMsg{Err: msg.err} }
	case errors.Is(msg.err, context.Canceled):
		return m, nil
	case msg.err != nil:
		m.due = true

		return m, func() tea.Msg { return NoticeMsg{Kind: Problem, Err: msg.err} }
	}

	m.loaded, m.err = true, nil
	m.extensions, m.settings, m.manual = msg.extensions, msg.settings, msg.manual

	if !slices.Contains(m.extensions.Versions, m.scope) {
		m.scope = ""
	}

	return m.refresh(), nil
}

// shows reports whether the tabs have rows, which take keys.
func (m Model) shows() bool {
	return m.loaded && m.err == nil && len(m.extensions.Versions) > 0
}

// press gives a key to the search while the user types, moves the scope with
// the arrows and gives any other key to the list.
func (m Model) press(msg tea.KeyPressMsg) Model {
	if !m.shows() {
		return m
	}

	if !m.Typing() {
		switch {
		case key.Matches(msg, m.keys.previous):
			return m.choose(-1)
		case key.Matches(msg, m.keys.next):
			return m.choose(1)
		}
	}

	m.lists[m.face], _ = m.lists[m.face].Press(msg)

	return m
}

// paste gives a paste to the search of the tab.
func (m Model) paste(msg tea.PasteMsg) Model {
	if m.shows() {
		m.lists[m.face] = m.lists[m.face].Paste(msg)
	}

	return m
}

// refresh gives each list the rows of the chosen scope.
func (m Model) refresh() Model {
	if m.manual == nil {
		return m
	}

	m.lists[Extensions] = m.lists[Extensions].SetContent(m.extensionContent())
	m.lists[Settings] = m.lists[Settings].SetContent(m.settingContent())

	return m
}
