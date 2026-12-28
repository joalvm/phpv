package config

import (
	"context"
	"errors"
	"slices"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/screen/window"
)

// Update applies a message: a key, a paste, a tick of the spinner or the
// result of a read or of a save. What the user must be told comes back as a
// NoticeMsg in the command.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		return m.tick(msg)
	case LoadedMsg:
		return m.read(msg)
	case SavedMsg:
		return m.saved(msg)
	case tea.KeyPressMsg:
		return m.press(msg)
	case tea.PasteMsg:
		return m.paste(msg)
	}

	return m, nil
}

// tick turns the spinner, while the layers are read for the first time and
// while a save runs.
func (m Model) tick(msg spinner.TickMsg) (Model, tea.Cmd) {
	if !m.saving && (m.err != nil || m.loaded) {
		return m, nil
	}

	var cmd tea.Cmd

	m.spinner, cmd = m.spinner.Update(msg)

	return m, cmd
}

// read takes what the layers gave. A failure with nothing to show is what Err
// returns, which the screen says in place of the rows; with rows to show it is
// a notice. Either way the tabs read again when the user comes back. The chosen
// version stays while it is installed, and so does the value being typed while
// its row is there. The changes that a save wrote, and the ones that are saved
// already, wait no more.
func (m Model) read(msg LoadedMsg) (Model, tea.Cmd) {
	if msg.saved {
		m.saving, m.pending = false, nil
		m = m.fit().refresh()
	}

	if msg.Err != nil {
		return m.unread(msg.Err)
	}

	m.loaded, m.err, m.stale = true, nil, false
	m.extensions, m.settings, m.manual, m.behind = msg.Extensions, msg.Settings, msg.Manual, msg.Behind

	if m.opts.Project == nil && !slices.Contains(m.extensions.Versions, m.scope) {
		m.scope = ""
	}

	m = m.prune().refresh()

	if row, found := m.lists[Settings].Current(); m.edit.open && (!found || row.ID != m.edit.at.name || m.scope != m.edit.at.scope) {
		m.edit = m.edit.end()
	}

	return m, nil
}

// unread takes err, the failure of a read of the layers.
func (m Model) unread(err error) (Model, tea.Cmd) {
	switch {
	case !m.loaded:
		m.err = err

		return m, nil
	case errors.Is(err, context.Canceled):
		return m, nil
	}

	m.stale = true
	said := failure(err)
	said.Read = true

	return m, noticed(said)
}

// Warn returns the command that tells the screen which php.ini the last read
// found behind the layers, and nothing when none is or it was told already.
func (m Model) Warn() (Model, tea.Cmd) {
	if len(m.behind) == 0 {
		return m, nil
	}

	versions := console.Names(m.behind).In(m.opts.Translator)
	key := m.opts.Translator.Plural("screen.config_stale", len(m.behind))
	m.behind = nil

	return m, noticed(window.NoticeMsg{Kind: window.Warning, Text: console.Text{Key: key, Args: []any{versions}}, Read: true})
}

// shows reports whether the tabs have rows, which take keys.
func (m Model) shows() bool {
	return m.loaded && m.err == nil && len(m.extensions.Versions) > 0
}

// press gives a key to the value or the search that the user types; else to
// what the tab does with it, and last to the list. The esc that the list does
// not take drops every change. While a save runs, only the keys that move do
// anything.
func (m Model) press(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case !m.shows() || (m.saving && !m.Moves(msg)):
		return m, nil
	case m.edit.open:
		return m.edited(msg)
	case !m.Typing():
		if next, cmd, taken := m.pressTab(msg); taken {
			return next, cmd
		}
	}

	var taken bool

	m.lists[m.face], taken = m.lists[m.face].Press(msg)

	if !taken && key.Matches(msg, m.keys.discard) {
		return m.dropAll(), nil
	}

	return m, nil
}

// pressTab applies the keys of the tab, and reports whether msg is one.
func (m Model) pressTab(msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
	switch {
	case key.Matches(msg, m.keys.save):
		next, cmd := m.save(phpini.ApplyOptions{})

		return next, cmd, true
	case key.Matches(msg, m.keys.previous):
		return m.choose(-1), nil, true
	case key.Matches(msg, m.keys.next):
		return m.choose(1), nil, true
	case m.face == Extensions && key.Matches(msg, m.keys.turn):
		next, cmd := m.turn()

		return next, cmd, true
	case m.face == Settings && key.Matches(msg, m.keys.edit):
		return m.openEditor(), nil, true
	case m.face == Settings && key.Matches(msg, m.keys.remove):
		return m.remove(), nil, true
	}

	return m, nil, false
}

// paste gives a paste to the value or the search that the user types.
func (m Model) paste(msg tea.PasteMsg) (Model, tea.Cmd) {
	switch {
	case !m.shows() || m.saving:
		return m, nil
	case m.edit.open:
		return m.pasteValue(msg)
	}

	m.lists[m.face] = m.lists[m.face].Paste(msg)

	return m, nil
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
