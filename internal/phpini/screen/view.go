package screen

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// The frame, from the top: the title and the active version, the tabs and
// the search hint, a blank line, then the grid or the list of keys, and,
// at the bottom of the window, a blank line and the footer.
const (
	topLines = 3
	margin   = 1
	gap      = "   "
)

// View draws the screen on the alternate screen, at the size of the
// terminal.
func (m model) View() tea.View {
	view := tea.NewView(m.frame())
	view.AltScreen = true

	return view
}

// frame returns every line of the screen, as many as the terminal has.
func (m model) frame() string {
	footer := m.footer()
	lines := []string{m.header(), m.tabs(), ""}

	body := m.body()
	if room := max(m.height-topLines-len(footer), 0); len(body) > room {
		body = body[:room]
	}

	lines = append(lines, body...)
	for len(lines)+len(footer) < m.height {
		lines = append(lines, "")
	}

	lines = append(lines, footer...)
	if m.height > 0 && len(lines) > m.height {
		lines = lines[len(lines)-m.height:]
	}

	for i, line := range lines {
		lines[i] = lipgloss.NewStyle().MaxWidth(m.width).Render(strings.TrimRight(line, " "))
	}

	return strings.Join(lines, "\n")
}

// header returns the first line: the name of the screen, and the active
// version at the right once it is known.
func (m model) header() string {
	return m.spread(m.text("screen.title"), m.active())
}

// active returns what the header says of the active version. It says
// nothing until the layers are read.
func (m model) active() string {
	switch {
	case !m.loaded:
		return ""
	case m.settings.EffectiveVersion == nil:
		return m.text("screen.active_none")
	}

	return m.text("screen.active", *m.settings.EffectiveVersion)
}

// tabs returns the line of the tabs: the current one between brackets, and
// the search of the tab at the right: its hint, or the text being typed or
// kept.
func (m model) tabs() string {
	names := []string{m.text("screen.tab_extensions"), m.text("screen.tab_settings")}

	labels := make([]string, 0, len(names))
	for i, name := range names {
		label := " " + name + " "
		if tab(i) == m.tab {
			label = "[" + name + "]"
		}

		labels = append(labels, label)
	}

	return m.spread(strings.Join(labels, " "), m.position().search.view(m.text("screen.search_hint")))
}

// spread returns left and right on one line, right at the right edge of
// the terminal, with the margin of the frame on both sides.
func (m model) spread(left, right string) string {
	left = strings.Repeat(" ", margin) + left
	right += strings.Repeat(" ", margin)

	space := m.width - lipgloss.Width(left) - lipgloss.Width(right)

	return left + strings.Repeat(" ", max(space, 1)) + right
}

// body returns the lines under the tabs: the spinner while the layers are
// being read, the list of keys when it is open, and the grid otherwise.
func (m model) body() []string {
	switch {
	case !m.loaded:
		return []string{strings.Repeat(" ", margin) + m.spinner.View() + " " + m.text("screen.loading")}
	case m.showHelp:
		return m.helpLines()
	}

	return m.grid()
}

// grid returns the grid of the current tab: its head, and the rows from
// the first one drawn, as many as fit, with the cursor between brackets.
func (m model) grid() []string {
	pos := m.position()
	data := m.data(m.tab)
	lay := layoutOf(data, m.width, pos.left, m.painter())
	lines := []string{lay.head()}

	for i := pos.top; i < min(pos.top+m.rowRoom(), len(data.visible)); i++ {
		cursor := -1
		if i == pos.row {
			cursor = pos.col
		}

		lines = append(lines, lay.line(data.row(i), cursor))
	}

	return lines
}

// helpLines returns the list of keys: its title, a blank line, and a line
// for each key, with its label and what it does. A text that is longer
// than the room it has wraps under itself.
func (m model) helpLines() []string {
	bindings := m.keys.list()
	width := 0

	for _, binding := range bindings {
		width = max(width, lipgloss.Width(binding.Help().Key))
	}

	room := max(m.width-2*margin-width-len(gap), 1)
	lines := []string{strings.Repeat(" ", margin) + m.text("screen.help_title"), ""}

	for _, binding := range bindings {
		help := binding.Help()
		label := help.Key + strings.Repeat(" ", width-lipgloss.Width(help.Key))

		for line := range strings.SplitSeq(lipgloss.Wrap(m.text(help.Desc), room, " "), "\n") {
			lines = append(lines, strings.Repeat(" ", margin)+label+gap+line)
			label = strings.Repeat(" ", width)
		}
	}

	return lines
}

// footer returns the lines under the grid: a blank line, then the basic
// keys of the tab, or the question of a q with changes pending, or the
// spinner while the changes apply, then how many changes are pending, and
// last the status, wrapped to the width of the terminal.
func (m model) footer() []string {
	lines := []string{""}

	switch {
	case m.applying:
		lines = append(lines, m.wrapped(m.spinner.View()+" "+m.text("screen.applying"), toneNone)...)
	case len(m.pending) > 0 && !m.confirmQuit:
		lines = append(lines, m.wrapped(m.keysText(), toneNone)...)
		lines = append(lines, m.wrapped(m.text("screen.pending", len(m.pending)), toneNone)...)
	default:
		lines = append(lines, m.wrapped(m.keysText(), toneNone)...)
	}

	if m.status.text != "" {
		lines = append(lines, m.wrapped(m.status.text, m.status.tone)...)
	}

	return lines
}

// keysText returns the line of keys under the grid: the ones that work
// now.
func (m model) keysText() string {
	switch {
	case m.confirmQuit:
		return m.text("screen.quit_pending", len(m.pending))
	case m.edit.open:
		return m.text("screen.footer_edit")
	case m.position().search.typing:
		return m.text("screen.footer_search")
	case m.tab == tabSettings:
		return m.text("screen.footer_settings")
	}

	return m.text("screen.footer_extensions")
}

// wrapped returns text in lines that fit the terminal between the margins,
// each painted in tone t.
func (m model) wrapped(text string, t tone) []string {
	var lines []string

	for line := range strings.SplitSeq(lipgloss.Wrap(text, max(m.width-2*margin, 1), " "), "\n") {
		lines = append(lines, strings.Repeat(" ", margin)+m.painter().paint(line, t))
	}

	return lines
}

// text returns the text of key in the user's language.
func (m model) text(key string, args ...any) string {
	return m.opts.Translator.Text(key, args...)
}
