package screen

import "charm.land/bubbles/v2/key"

// keyMap holds the keys of the screen, in the order of the list that ?
// opens. The help of a binding is the label drawn at the left of the list
// and the key of its text in screen.toml.
type keyMap struct {
	rows    key.Binding
	pages   key.Binding
	ends    key.Binding
	columns key.Binding
	tab     key.Binding
	space   key.Binding
	enter   key.Binding
	inherit key.Binding
	search  key.Binding
	apply   key.Binding
	esc     key.Binding
	help    key.Binding
	quit    key.Binding
	quitNow key.Binding
}

// newKeyMap returns the keys that the spec gives the screen.
func newKeyMap() keyMap {
	return keyMap{
		rows:    key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑ ↓", "screen.key_rows")),
		pages:   key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup pgdown", "screen.key_pages")),
		ends:    key.NewBinding(key.WithKeys("home", "end"), key.WithHelp("home end", "screen.key_ends")),
		columns: key.NewBinding(key.WithKeys("left", "right"), key.WithHelp("← →", "screen.key_columns")),
		tab:     key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "screen.key_tab")),
		space:   key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "screen.key_space")),
		enter:   key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "screen.key_enter")),
		inherit: key.NewBinding(key.WithKeys("delete"), key.WithHelp("delete", "screen.key_delete")),
		search:  key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "screen.key_search")),
		apply:   key.NewBinding(key.WithKeys("ctrl+s"), key.WithHelp("ctrl+s", "screen.key_apply")),
		esc:     key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "screen.key_esc")),
		help:    key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "screen.key_help")),
		quit:    key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "screen.key_quit")),
		quitNow: key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "screen.key_quit_now")),
	}
}

// list returns every key, in the order that ? lists them.
func (k keyMap) list() []key.Binding {
	return []key.Binding{
		k.rows, k.pages, k.ends, k.columns, k.tab, k.space, k.enter,
		k.inherit, k.search, k.apply, k.esc, k.help, k.quit, k.quitNow,
	}
}
