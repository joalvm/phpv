package screen

import (
	"cmp"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
)

// headerMsg is what reading the header returns: the active PHP.
type headerMsg struct {
	// active is the patch version of the active PHP, or its minor version
	// when phpv cannot read the patch or the version is damaged, and empty
	// when none is active.
	active string

	// read is true once the active PHP was read. The header says nothing of
	// it before.
	read bool
}

// readHeader reads the active PHP.
func (m Model) readHeader() tea.Cmd {
	return func() tea.Msg {
		active, found, err := m.opts.Versions.Active()
		if damaged, ok := errors.AsType[*home.DamagedError](err); ok {
			return headerMsg{active: damaged.Minor, read: true}
		}

		if err != nil {
			return headerMsg{}
		}

		if !found {
			return headerMsg{read: true}
		}

		return headerMsg{active: cmp.Or(active.Patch, active.Minor), read: true}
	}
}

// headerLine returns the first line of the frame: the badge of phpv, and the
// active PHP at the right edge.
func (m Model) headerLine(width int) string {
	badge := m.printed(func(c *console.Console) error { return c.Heading("") })[1]

	return m.spread(badge, m.activePHP(), width)
}

// activePHP returns what the header says of the active PHP, and nothing until
// it is read.
func (m Model) activePHP() string {
	switch {
	case !m.header.read:
		return ""
	case m.header.active == "":
		return m.paint(console.ToneFaint, m.text("screen.active_none"))
	}

	return m.paint(console.ToneFaint, m.text("screen.active")) + " " + m.paint(console.ToneStrong, m.header.active)
}

// spread returns left and right on one line of width columns, right at the
// edge of the frame. When both do not fit, right goes after left, and the
// frame cuts the line.
func (m Model) spread(left, right string, width int) string {
	if right == "" {
		return left
	}

	return left + strings.Repeat(" ", max(width-console.Width(left)-console.Width(right), minGap)) + right
}
