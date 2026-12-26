package screen

import (
	"charm.land/bubbles/v2/key"

	"github.com/joalvm/phpv/internal/screen/matrix"
)

// keyMap holds the keys that every tab shares. The help of a binding is the
// label drawn at the left of the list that ? opens and the key of its text
// in screen.toml.
type keyMap struct {
	next     key.Binding
	previous key.Binding
	numbers  key.Binding
	help     key.Binding
	back     key.Binding
	quit     key.Binding
	quitNow  key.Binding

	// scroll moves the list of keys when it does not fit.
	scroll scrollKeys
}

// newKeyMap returns the keys that the spec gives the screen.
func newKeyMap() keyMap {
	return keyMap{
		next:     key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab shift+tab", "screen.key_tabs")),
		previous: key.NewBinding(key.WithKeys("shift+tab")),
		numbers:  key.NewBinding(key.WithKeys("1", "2", "3", "4", "5"), key.WithHelp("1-5", "screen.key_numbers")),
		help:     key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "screen.key_help")),
		back:     key.NewBinding(key.WithKeys("esc")),
		quit:     key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "screen.key_quit")),
		quitNow:  key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "screen.key_quit_now")),
		scroll:   newScrollKeys(),
	}
}

// list returns the keys that the screen takes for every tab, in the order of
// the list that ? opens, which the keys of the tab precede.
func (k keyMap) list() []key.Binding {
	return []key.Binding{k.next, k.numbers, k.help, k.quit, k.quitNow}
}

// numberTab returns the tab that the number key name opens.
func numberTab(name string) Tab {
	return Tab(name[0] - '1')
}

// shared returns the keys of the list that ? opens that belong to the screen,
// as hints.
func (m Model) shared() []matrix.Hint {
	return m.hintsOf(m.keys.list()...)
}

// hintsOf returns bindings as the list that ? opens shows them.
func (m Model) hintsOf(bindings ...key.Binding) []matrix.Hint {
	hints := make([]matrix.Hint, 0, len(bindings))

	for _, binding := range bindings {
		help := binding.Help()
		hints = append(hints, matrix.Hint{Key: help.Key, Word: m.text(help.Desc)})
	}

	return hints
}
