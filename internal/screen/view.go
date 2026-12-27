package screen

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/screen/config"
)

const (
	// indentation is the space at the left of every line of the frame.
	indentation = "  "

	// minGap is the fewest spaces between two things on one line.
	minGap = 2

	// tabGap is the space between two tabs.
	tabGap = "   "
)

// layout is the frame of the screen, from the top, as each of its parts
// takes the rows of the terminal: the header and the tabs, then the body of
// the tab with the notice under it, then the rule and the footer, which end at
// the last row.
type layout struct {
	head   []string
	notice []string
	foot   []string

	// room is how many rows the body of the tab has.
	room int
}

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
	room := m.layout().room
	m.config = m.config.HideText(m.hidesText()).Resize(m.frameWidth(), room)

	m = m.fitVersions(m.frameWidth(), room).fitComposer(m.frameWidth(), room).fitDiagnosis(m.frameWidth(), room)

	return m.fitHelp(room)
}

// layout returns the frame at the size of the terminal. The notice goes
// before the body: the body shrinks, and the notice is cut only when it takes
// more rows than the frame leaves. The blocks of what was done are cut first,
// from the top, so an error and its hint stay.
func (m Model) layout() layout {
	width := m.frameWidth()
	frame := layout{head: m.head(width), foot: m.foot(width)}

	left := max(m.height-len(frame.head)-len(frame.foot), 0)
	done, rest := m.noticeLines(width)
	gone := min(max(len(done)+len(rest)-left, 0), len(done))
	notice := slices.Concat(done[gone:], rest)

	frame.notice = notice[:min(len(notice), left)]
	frame.room = left - len(frame.notice)

	return frame
}

// frame returns every line of the screen, as many as the terminal has: when it
// has fewer than the frame needs, the top goes.
func (m Model) frame() []string {
	width := m.frameWidth()
	frame := m.layout()

	body := m.bodyLines(width)
	if len(body) > frame.room && len(frame.notice) == 0 {
		// The second line of the text of a row takes the empty line over the
		// rule, so no row of its list moves with the cursor.
		frame.room, frame.foot = frame.room+1, frame.foot[1:]
	}

	body = body[:min(len(body), frame.room)]
	for len(body) < frame.room {
		body = append(body, "")
	}

	lines := slices.Concat(frame.head, body, frame.notice, frame.foot)
	lines = lines[max(len(lines)-m.height, 0):]

	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "…")
	}

	return lines
}

// fitHelp gives the list of keys, when it is open, the room that the frame
// leaves it.
func (m Model) fitHelp(room int) Model {
	if m.help {
		m.helpScroll = m.helpScroll.fit(room, len(m.helpLines(m.frameWidth())))
	}

	return m
}

// bodyLines returns the lines under the tabs: the rows of the list of keys that
// show when it is open, and what the tab shows otherwise.
func (m Model) bodyLines(width int) []string {
	if m.help {
		return m.helpScroll.shown(m.helpLines(width))
	}

	return m.body()
}

// head returns the rows above the body: the header, an empty row, the tabs,
// and the line under the open one.
func (m Model) head(width int) []string {
	tabs, mark := m.tabs(width)

	return []string{m.headerLine(width), "", tabs, mark}
}

// tabs returns the line of the tabs, each with its number, and under it the
// line that marks the open one. A terminal that is too narrow for the names
// has them for the open tab only, so the user always knows where they are.
func (m Model) tabs(width int) (tabs, mark string) {
	tabs, mark = m.strip(func(Tab) bool { return true })
	if console.Width(tabs) > width {
		tabs, mark = m.strip(func(t Tab) bool { return t == m.tab })
	}

	return tabs, mark
}

// strip returns the line of the tabs, with the name of each tab that named
// says yes to, and the line that marks the open tab.
func (m Model) strip(named func(Tab) bool) (tabs, mark string) {
	var line, under strings.Builder

	line.WriteString(indentation)
	under.WriteString(indentation)

	for t := range Tab(tabCount) {
		if t > 0 {
			line.WriteString(tabGap)
			under.WriteString(tabGap)
		}

		label := strconv.Itoa(int(t) + 1)
		text := m.paint(console.ToneFaint, label)

		if named(t) {
			name := m.text(t.key())
			label += " " + name
			text += " " + m.paint(m.nameTone(t), name)
		}

		line.WriteString(text)

		if t == m.tab {
			under.WriteString(m.paint(console.ToneAccent, strings.Repeat("═", console.Width(label))))
		} else {
			under.WriteString(strings.Repeat(" ", console.Width(label)))
		}
	}

	return line.String(), strings.TrimRight(under.String(), " ")
}

// nameTone returns the tone of the name of tab t: strong for the open tab.
func (m Model) nameTone(t Tab) console.Tone {
	if t == m.tab {
		return console.ToneStrong
	}

	return console.ToneFaint
}

// foot returns the rows under the notice: an empty row, the rule, and the
// footer.
func (m Model) foot(width int) []string {
	rule := indentation + m.paint(console.ToneRule, strings.Repeat("─", max(width-len(indentation), 0)))

	return append([]string{"", rule}, m.footerLines(width)...)
}

// footerLines returns the keys of the footer, each strong with its word faint
// after it, two spaces apart, and as many lines as the width needs.
func (m Model) footerLines(width int) []string {
	var lines []string

	var line strings.Builder

	used := 0

	for _, hint := range m.footerHints() {
		piece := m.paint(console.ToneStrong, hint.Key) + " " + m.paint(console.ToneFaint, hint.Word)
		size := console.Width(hint.Key) + 1 + console.Width(hint.Word)

		switch {
		case used == 0:
			line.WriteString(indentation)

			used = len(indentation)
		case used+minGap+size > width:
			lines = append(lines, line.String())
			line.Reset()
			line.WriteString(indentation)

			used = len(indentation)
		default:
			line.WriteString(strings.Repeat(" ", minGap))

			used += minGap
		}

		line.WriteString(piece)

		used += size
	}

	return append(lines, line.String())
}

// footerHints returns the keys of the footer: the ones of the tab, and the ones
// of the screen, which are no use while a tab takes every key, when only ctrl+c
// is left; the editor of a value has its own two keys only. The list of keys has
// the ones that scroll it, when it does not fit, and the ones that close it and
// quit.
func (m Model) footerHints() []config.Hint {
	switch {
	case m.help:
		return m.helpHints()
	case m.config.Editing():
		return m.hints()
	case m.typing():
		return append(m.hints(), config.Hint{Key: "ctrl+c", Word: m.text("screen.word_quit")})
	}

	return append(m.hints(),
		config.Hint{Key: "?", Word: m.text("screen.word_help")},
		config.Hint{Key: "q", Word: m.text("screen.word_quit")},
	)
}

// helpHints returns the keys of the footer while the list of keys is open.
func (m Model) helpHints() []config.Hint {
	hints := []config.Hint{{Key: "?", Word: m.text("screen.word_close")}, {Key: "q", Word: m.text("screen.word_quit")}}
	if !m.helpScroll.hides(len(m.helpLines(m.frameWidth()))) {
		return hints
	}

	return slices.Insert(hints, 0, config.Hint{Key: "↑↓", Word: m.text("screen.word_move")})
}

// helpLines returns the list of keys: its title, an empty row, and a row for
// each key, with its label and what it does. A text that is longer than the
// room it has goes on under itself.
func (m Model) helpLines(width int) []string {
	rows := slices.Concat(m.keysWithMouse(), m.shared())
	labels := 0

	for _, row := range rows {
		labels = max(labels, console.Width(row.Key))
	}

	room := max(width-len(indentation)-labels-len(tabGap), 1)
	lines := []string{indentation + m.paint(console.ToneStrong, m.text("screen.help_title")), ""}

	for _, row := range rows {
		label := m.paint(console.ToneStrong, row.Key) + strings.Repeat(" ", labels-console.Width(row.Key))

		for _, text := range strings.Split(ansi.Wrap(row.Word, room, " "), "\n") {
			lines = append(lines, indentation+label+tabGap+text)
			label = strings.Repeat(" ", labels)
		}
	}

	return lines
}
