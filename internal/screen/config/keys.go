package config

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// keyMap is the keys of the tabs. The keys of the search are the list's own,
// and the ones of the editor are the editor's.
type keyMap struct {
	previous, next     key.Binding
	turn, edit, remove key.Binding
	discard, save      key.Binding

	// rows, pages and ends are the keys of the cursor, which the list takes.
	rows, pages, ends key.Binding
}

// newKeyMap returns the keys of the tabs.
func newKeyMap() keyMap {
	return keyMap{
		previous: key.NewBinding(key.WithKeys("left")),
		next:     key.NewBinding(key.WithKeys("right")),
		turn:     key.NewBinding(key.WithKeys("space")),
		edit:     key.NewBinding(key.WithKeys("enter")),
		remove:   key.NewBinding(key.WithKeys("delete")),
		discard:  key.NewBinding(key.WithKeys("esc")),
		save:     key.NewBinding(key.WithKeys("ctrl+s")),
		rows:     key.NewBinding(key.WithKeys("up", "down")),
		pages:    key.NewBinding(key.WithKeys("pgup", "pgdown")),
		ends:     key.NewBinding(key.WithKeys("home", "end")),
	}
}

// Moves reports whether msg is a key that moves the cursor or the scope, which
// changes nothing.
func (m Model) Moves(msg tea.KeyPressMsg) bool {
	return key.Matches(msg, m.keys.rows, m.keys.pages, m.keys.ends, m.keys.previous, m.keys.next)
}
