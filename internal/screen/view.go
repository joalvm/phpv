package screen

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/screen/window"
)

// indentation is the space at the left of every line of the frame.
const indentation = window.Indentation

// View draws the screen on the alternate screen, at the size of the terminal.
func (m Model) View() tea.View {
	view := tea.NewView(strings.Join(m.frame(), "\n"))
	view.AltScreen = true
	// The mouse is read for its wheel, and the terminal gets it back on exit.
	view.MouseMode = tea.MouseModeCellMotion

	return view
}

// fit gives the tab the room that the frame leaves it. A tab whose rows do not
// fit adds a key to the footer, which takes one more row in a narrow terminal,
// so the room is measured again with what the footer says.
func (m Model) fit() Model {
	return m.resized().resized()
}

// resized gives the tab, or the list of keys, the room that the frame, as it
// is now, leaves it.
func (m Model) resized() Model {
	room := m.layout().Room
	m.config = m.config.HideText(m.hidesText()).Resize(m.frameWidth(), room)

	m = m.fitVersions(m.frameWidth(), room).fitComposer(m.frameWidth(), room).fitDiagnosis(m.frameWidth(), room)

	return m.fitHelp(room)
}

// layout returns the frame at the size of the terminal: the header and the
// tabs, then the body of the tab with the notice under it, then the footer.
func (m Model) layout() window.Layout {
	width := m.frameWidth()
	done, rest := m.strip.Lines(m.look(), width)

	return window.Place(m.head(width), done, rest, m.look().Foot(m.footerHints(), width), m.height)
}

// frame returns every line of the screen, as many as the terminal has.
func (m Model) frame() []string {
	width := m.frameWidth()

	return m.layout().Lines(m.bodyLines(width), width, m.height)
}

// fitHelp gives the list of keys, when it is open, the room that the frame
// leaves it.
func (m Model) fitHelp(room int) Model {
	if m.help.Open {
		m.help = m.help.Fit(room, len(m.helpLines(m.frameWidth())))
	}

	return m
}

// bodyLines returns the lines under the tabs: the rows of the list of keys that
// show when it is open, and what the tab shows otherwise.
func (m Model) bodyLines(width int) []string {
	if m.help.Open {
		return m.help.Shown(m.helpLines(width))
	}

	return m.body()
}

// head returns the rows above the body: the header, an empty row, the tabs,
// and the line under the open one.
func (m Model) head(width int) []string {
	names := make([]string, tabCount)
	for t := range names {
		names[t] = m.text(Tab(t).key())
	}

	tabs, mark := m.look().Tabs(names, int(m.tab), width)

	return []string{m.headerLine(width), "", tabs, mark}
}

// footerHints returns the keys of the footer: the ones of the tab, and the ones
// of the screen, which are no use while a tab takes every key, when only ctrl+c
// is left; the editor of a value has its own two keys only. The list of keys has
// the ones that scroll it, when it does not fit, and the ones that close it and
// quit.
func (m Model) footerHints() []window.Hint {
	switch {
	case m.help.Open:
		return m.help.Hints(m.look(), len(m.helpLines(m.frameWidth())))
	case m.config.Editing():
		return m.hints()
	case m.typing():
		return append(m.hints(), window.Hint{Key: "ctrl+c", Word: m.text("screen.word_quit")})
	}

	return append(m.hints(),
		window.Hint{Key: "?", Word: m.text("screen.word_help")},
		window.Hint{Key: "q", Word: m.text("screen.word_quit")},
	)
}
