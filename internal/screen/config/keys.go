package config

import "charm.land/bubbles/v2/key"

// keyMap is the keys of the tabs. The keys of the cursor and of the search are
// the list's own, and the ones of the editor are the editor's.
type keyMap struct {
	previous, next     key.Binding
	turn, edit, remove key.Binding
	discard            key.Binding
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
	}
}
