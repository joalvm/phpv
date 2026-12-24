package screen

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/screen/matrix"
)

// versionsKeys are the keys of the tab Versions.
type versionsKeys struct {
	rows   key.Binding
	pages  key.Binding
	ends   key.Binding
	enter  key.Binding
	update key.Binding
	remove key.Binding
	ended  key.Binding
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
		ended:  key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "screen.key_versions_ended")),
	}
}

// moved returns the tab with the cursor on the row that the key name moves it
// to, which is never before the first version nor after Composer.
func (v versionsTab) moved(name string) versionsTab {
	last := len(v.shown())
	page := max(v.window-1, 1)

	switch name {
	case "up":
		v.cursor--
	case "down":
		v.cursor++
	case "pgup":
		v.cursor -= page
	case "pgdown":
		v.cursor += page
	case "home":
		v.cursor = 0
	case "end":
		v.cursor = last
	}

	v.cursor = min(max(v.cursor, 0), last)

	return v
}

// toggled returns the tab with the versions that PHP no longer supports shown
// or hidden, and the cursor on the row that it was on.
func (v versionsTab) toggled() versionsTab {
	version, onVersion := v.current()
	onComposer := v.onComposer()
	v.all = !v.all

	switch {
	case onVersion:
		v = v.moveTo(version.Minor)
	case onComposer:
		v.cursor = len(v.shown())
	}

	return v
}

// fitVersions gives the tab the room that the frame leaves it. Every row shows
// when it can, with the box under Composer; the box goes first when they do
// not fit, and then the rows scroll between the line of the columns and
// Composer, which stay where they are, with the cursor in sight.
func (m Model) fitVersions(room int) Model {
	v := m.versions
	items := v.items()
	whole := 1 + items + 2

	v.room = room
	v.box = room >= whole+boxRows+1
	v.window = items

	if room < whole {
		v.window = max(room-3, 1)
	}

	v.top = min(max(v.top, 0), max(items-v.window, 0))

	if !v.onComposer() {
		v.top = min(max(v.top, v.cursor-v.window+1), v.cursor)
	}

	m.versions = v

	return m
}

// pressInVersions applies a key of the tab. The keys that move and show the
// versions work while a change runs, and the ones that start another do
// nothing, since two changes never run at once.
func (m Model) pressInVersions(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	v := m.versions

	switch {
	case key.Matches(msg, v.keys.rows, v.keys.pages, v.keys.ends):
		m.versions = v.moved(msg.String())
	case key.Matches(msg, v.keys.ended):
		m.versions = v.toggled()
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

// versionsHints returns the keys of the tab for the footer. The key that moves
// is there when rows are out of sight, and Enter says what it does to the row
// of the cursor, or is not there when it does nothing.
func (m Model) versionsHints() []matrix.Hint {
	v := m.versions
	if !v.loaded {
		return nil
	}

	var hints []matrix.Hint

	if v.items() > v.window {
		hints = append(hints, matrix.Hint{Key: "↑↓", Word: m.text("screen.word_move")})
	}

	if word, does := m.enterWord(); does {
		hints = append(hints, matrix.Hint{Key: "enter", Word: m.text(word)})
	}

	return append(hints,
		matrix.Hint{Key: "u", Word: m.text("screen.word_update")},
		matrix.Hint{Key: "x", Word: m.text("screen.word_remove")},
	)
}

// enterWord returns the key of the word that says what Enter does on the row
// of the cursor, and false when it does nothing there.
func (m Model) enterWord() (string, bool) {
	v := m.versions

	if version, onVersion := v.current(); onVersion {
		switch {
		case version.Damaged:
			return "screen.word_repair", true
		case version.Active:
			return "", false
		case version.Installed:
			return "screen.word_activate", true
		}

		return "screen.word_install", true
	}

	switch composer := v.overview.Composer; {
	case !composer.Installed:
		return "screen.word_install", true
	case composer.Behind:
		return "screen.word_update", true
	}

	return "", false
}

// versionsKeysList returns every key of the tab, for the list that ? opens.
func (m Model) versionsKeysList() []matrix.Hint {
	k := m.versions.keys
	bindings := []key.Binding{k.rows, k.pages, k.ends, k.enter, k.update, k.remove, k.ended}
	hints := make([]matrix.Hint, 0, len(bindings))

	for _, binding := range bindings {
		help := binding.Help()
		hints = append(hints, matrix.Hint{Key: help.Key, Word: m.text(help.Desc)})
	}

	return hints
}
