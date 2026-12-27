package syncwindow

import (
	"slices"

	"charm.land/bubbles/v2/key"

	"github.com/joalvm/phpv/internal/screen/window"
)

// keyMap holds the keys of the window: the ones that it shares with the full
// screen, and the ones of its two tabs.
type keyMap struct {
	window.Keys

	next, previous, numbers key.Binding
}

// newKeyMap returns the keys of the window.
func newKeyMap() keyMap {
	return keyMap{
		Keys:     window.NewKeys(),
		next:     key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab shift+tab", "screen.key_tabs")),
		previous: key.NewBinding(key.WithKeys("shift+tab")),
		numbers:  key.NewBinding(key.WithKeys("1", "2"), key.WithHelp("1 2", "screen.key_numbers")),
	}
}

// footerHints returns the keys of the footer: the ones of the tab, and the ones
// of the window, which are no use while the tab takes every key, when only
// ctrl+c is left; the editor of a value has its own two keys only. The list of
// keys has the ones that scroll it, when it does not fit, and the ones that
// close it and quit.
func (m Model) footerHints() []window.Hint {
	switch {
	case m.help.Open:
		return m.help.Hints(m.look(), len(m.helpLines(m.frameWidth())))
	case m.config.Editing():
		return m.config.Hints()
	case m.config.Typing():
		return append(m.config.Hints(), window.Hint{Key: "ctrl+c", Word: m.text("screen.word_quit")})
	}

	return append(m.config.Hints(),
		window.Hint{Key: "v", Word: m.text("screen.sync_word_change_php")},
		window.Hint{Key: "?", Word: m.text("screen.word_help")},
		window.Hint{Key: "q", Word: m.text("screen.word_quit")},
	)
}

// helpLines returns the list of keys: the ones of the tabs, with the mouse after
// the ones that move, and then the ones of the window.
func (m Model) helpLines(width int) []string {
	// The rows, the pages and the ends.
	const moving = 3

	rows := slices.Concat(
		m.look().WithMouse(m.config.Keys(), moving),
		[]window.Hint{{Key: "v", Word: m.text("screen.sync_key_change_php")}},
		m.look().HintsOf(m.keys.next, m.keys.numbers, m.keys.Help, m.keys.Quit, m.keys.QuitNow),
	)

	return m.look().HelpLines(rows, width)
}
