package screen

import (
	"slices"

	"charm.land/bubbles/v2/key"

	"github.com/joalvm/phpv/internal/screen/window"
)

// keyMap holds the keys that every tab shares: the ones of both windows, and
// the ones of the tabs.
type keyMap struct {
	window.Keys

	next     key.Binding
	previous key.Binding
	numbers  key.Binding
}

// newKeyMap returns the keys that the spec gives the screen.
func newKeyMap() keyMap {
	return keyMap{
		Keys:     window.NewKeys(),
		next:     key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab shift+tab", "screen.key_tabs")),
		previous: key.NewBinding(key.WithKeys("shift+tab")),
		numbers:  key.NewBinding(key.WithKeys("1", "2", "3", "4", "5"), key.WithHelp("1-5", "screen.key_numbers")),
	}
}

// list returns the keys that the screen takes for every tab, in the order of
// the list that ? opens, which the keys of the tab precede.
func (k keyMap) list() []key.Binding {
	return []key.Binding{k.next, k.numbers, k.Help, k.Quit, k.QuitNow}
}

// numberTab returns the tab that the number key name opens.
func numberTab(name string) Tab {
	return Tab(name[0] - '1')
}

// helpLines returns the list of keys of the open tab, then the ones of the
// screen.
func (m Model) helpLines(width int) []string {
	rows := slices.Concat(m.keysWithMouse(), m.look().HintsOf(m.keys.list()...))

	return m.look().HelpLines(rows, width)
}
