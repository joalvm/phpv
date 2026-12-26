package config

import "charm.land/bubbles/v2/key"

// keyMap is the keys of the tabs. The keys of the cursor and of the search are
// the list's own.
type keyMap struct {
	previous, next key.Binding
}

// newKeyMap returns the keys of the tabs.
func newKeyMap() keyMap {
	return keyMap{
		previous: key.NewBinding(key.WithKeys("left")),
		next:     key.NewBinding(key.WithKeys("right")),
	}
}
