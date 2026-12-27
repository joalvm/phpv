package syncwindow

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/screen/window"
)

const (
	// leastList is the fewest rows of the body that the header leaves to a
	// tab: the search, the names of the columns, the title of a section and two
	// rows.
	leastList = 5

	// leastBox is the fewest rows that it leaves to the box of PHP: an empty
	// line, the two of its frame, a version and the two lines under it.
	leastBox = 6
)

// View draws the window on the alternate screen, at the size of the terminal.
func (m Model) View() tea.View {
	view := tea.NewView(strings.Join(m.frame(), "\n"))
	view.AltScreen = true
	// The mouse is read for its wheel, and the terminal gets it back on exit.
	view.MouseMode = tea.MouseModeCellMotion

	return view
}

// frameWidth is how many columns the frame fills, which are those of a line
// that a command prints.
func (m Model) frameWidth() int {
	return console.LineWidth(m.width)
}

// fit gives the tab, or the list of keys, the room that the frame leaves it. A
// tab whose rows do not fit adds a key to the footer, which takes one more row
// in a narrow terminal, so the room is measured again with what the footer says.
func (m Model) fit() Model {
	return m.resized().resized()
}

// resized gives the tab, or the list of keys, the room that the frame, as it is
// now, leaves it.
func (m Model) resized() Model {
	layout, _ := m.layout()
	m.config = m.config.HideText(m.strip.HidesText()).Resize(m.frameWidth(), layout.Room)

	if m.help.Open {
		m.help = m.help.Fit(layout.Room, len(m.helpLines(m.frameWidth())))
	}

	return m
}

// layout returns the frame at the size of the terminal, whose body has one row
// at least, and whether it is so low that the footer is its keys alone, without
// the empty line and the rule over them.
func (m Model) layout() (window.Layout, bool) {
	width := m.frameWidth()
	done, rest := m.strip.Lines(m.look(), width)
	foot := m.look().Foot(m.footerHints(), width)

	// The title, one row of the body and the whole foot.
	low := m.height < len(foot)+2
	if low {
		foot = foot[2:]
	}

	head := m.head(width, m.height-len(foot)-m.leastBody())
	layout := window.Place(head, done, rest, foot, m.height-1)
	layout.Room++

	return layout, low
}

// frame returns every line of the window, as many as the terminal has.
func (m Model) frame() []string {
	width := m.frameWidth()
	layout, low := m.layout()

	body := m.bodyLines(width)
	// Without the empty line over the rule, no second line of the text of a row
	// has where to go.
	if low {
		body = body[:min(len(body), layout.Room)]
	}

	return layout.Lines(body, width, m.height)
}

// leastBody returns the fewest rows of the body that the header leaves: the
// ones of the box of PHP with one version, or of the tab.
func (m Model) leastBody() int {
	if m.box.open {
		return leastBox
	}

	return leastList
}

// bodyLines returns the lines under the header: the rows of the list of keys
// that show when it is open, the box of PHP, why the layers could not be read,
// or the tab.
func (m Model) bodyLines(width int) []string {
	if m.help.Open {
		return m.help.Shown(m.helpLines(width))
	}

	if m.box.open {
		return m.boxLines(width)
	}

	if err := m.config.Err(); err != nil {
		return m.look().ProblemLines(err, width)
	}

	return m.config.View()
}
