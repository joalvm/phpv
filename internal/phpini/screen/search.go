package screen

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// search is the filter of a tab: the text that its rows must hold in their
// name, and whether the user is still typing it.
type search struct {
	input  textinput.Model
	typing bool
}

// newSearch returns an empty filter. The text input only keeps the text
// and the place of the caret; the screen draws both itself.
func newSearch() search {
	input := textinput.New()
	input.Prompt = ""
	input.SetVirtualCursor(false)

	return search{input: input}
}

// text returns what the user typed.
func (s search) text() string {
	return s.input.Value()
}

// matches reports whether name holds the text of the filter, without
// regard to case. An empty filter matches every name.
func (s search) matches(name string) bool {
	return strings.Contains(strings.ToLower(name), strings.ToLower(s.text()))
}

// open starts typing, after the text that is already there.
func (s search) open() search {
	s.typing = true
	s.input.CursorEnd()
	_ = s.input.Focus()

	return s
}

// keep stops typing and keeps the filter.
func (s search) keep() search {
	s.typing = false
	s.input.Blur()

	return s
}

// clear stops typing and drops the filter.
func (s search) clear() search {
	s.typing = false
	s.input.Blur()
	s.input.Reset()

	return s
}

// edit applies a key or a paste to the text.
func (s search) edit(msg tea.Msg) search {
	s.input, _ = s.input.Update(msg)

	return s
}

// active reports whether the filter is being typed or has a text, so that
// esc has something to close.
func (s search) active() bool {
	return s.typing || s.text() != ""
}

// view returns the filter as the header shows it: the hint while there is
// no text, the text with a caret while the user types, and the text alone
// once it is kept.
func (s search) view(hint string) string {
	text := []rune(s.text())

	switch {
	case s.typing:
		at := min(s.input.Position(), len(text))

		return "/ " + string(text[:at]) + "_" + string(text[at:])
	case len(text) > 0:
		return "/ " + string(text)
	}

	return hint
}

// openSearch starts typing the filter of the current tab.
func (m model) openSearch() model {
	m.positions[m.tab].search = m.positions[m.tab].search.open()

	return m
}

// typed applies a key while the user types the filter: enter keeps it and
// esc drops it, the keys that move between rows still do, and every other
// key edits the text. A change of the text sends the cursor to the first
// row.
func (m model) typed(msg tea.KeyPressMsg) model {
	pos := m.positions[m.tab]

	switch msg.String() {
	case "enter":
		pos.search = pos.search.keep()
	case "esc":
		pos.search, pos.row, pos.top = pos.search.clear(), 0, 0
	case "up", "down", "pgup", "pgdown":
		return m.navigate(msg)
	default:
		return m.typeInto(msg)
	}

	m.positions[m.tab] = pos

	return m.fit()
}

// typeInto applies a key or a paste to the text of the filter. A change of
// the text sends the cursor to the first row.
func (m model) typeInto(msg tea.Msg) model {
	pos := m.positions[m.tab]
	before := pos.search.text()

	pos.search = pos.search.edit(msg)
	if pos.search.text() != before {
		pos.row, pos.top = 0, 0
	}

	m.positions[m.tab] = pos

	return m.fit()
}
