package screen

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/screen/window"
)

// versionsKeys are the keys of the tab Versions.
type versionsKeys struct {
	rows   key.Binding
	pages  key.Binding
	ends   key.Binding
	enter  key.Binding
	update key.Binding
	remove key.Binding
}

// newVersionsKeys returns the keys that the spec gives the tab.
func newVersionsKeys() versionsKeys {
	return versionsKeys{
		rows:   key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑ ↓", "screen.key_rows")),
		pages:  key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup pgdown", "screen.key_pages")),
		ends:   key.NewBinding(key.WithKeys("home", "end"), key.WithHelp("home end", "screen.key_ends")),
		enter:  key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "screen.key_versions_enter")),
		update: key.NewBinding(key.WithKeys("u"), key.WithHelp("u", "screen.key_versions_update")),
		remove: key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "screen.key_versions_remove")),
	}
}

// pressInVersions applies a key of the tab. The keys that move work while a
// change runs, and the ones that start another do nothing, since two changes
// never run at once.
func (m Model) pressInVersions(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	v := m.versions

	switch {
	case key.Matches(msg, v.keys.rows, v.keys.pages, v.keys.ends):
		m.versions.list, _ = v.list.Press(msg)
	case m.working() || !v.loaded:
		return m, nil
	case key.Matches(msg, v.keys.enter):
		return m.change()
	case key.Matches(msg, v.keys.update):
		return m.updateAll()
	case key.Matches(msg, v.keys.remove):
		return m.checkRemove()
	}

	return m, nil
}

// versionsHints returns the keys of the tab for the footer. Enter says what it
// does to the row of the cursor, or is not there when it does nothing.
func (m Model) versionsHints() []window.Hint {
	if !m.versions.loaded {
		return nil
	}

	var hints []window.Hint

	if word, does := m.enterWord(); does {
		hints = append(hints, window.Hint{Key: "enter", Word: m.text(word)})
	}

	return append(hints,
		window.Hint{Key: "u", Word: m.text("screen.word_update")},
		window.Hint{Key: "x", Word: m.text("screen.word_remove")},
	)
}

// enterWord returns the key of the word that says what Enter does on the row
// of the cursor, and false when it does nothing there.
func (m Model) enterWord() (string, bool) {
	version, onVersion := m.versions.current()

	switch {
	case !onVersion || version.Active && !version.Damaged:
		return "", false
	case version.Damaged:
		return "screen.word_repair", true
	case version.Installed:
		return "screen.word_activate", true
	}

	return "screen.word_install", true
}

// versionsKeysList returns every key of the tab, for the list that ? opens.
func (m Model) versionsKeysList() []window.Hint {
	k := m.versions.keys

	return m.look().HintsOf(k.rows, k.pages, k.ends, k.enter, k.update, k.remove)
}
