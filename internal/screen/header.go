package screen

import (
	"cmp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/project"
)

// headerMsg is what reading the header returns: the name of the project of
// the current folder, which is empty when there is none, who asks for each
// extension in it, and the active PHP.
type headerMsg struct {
	project string

	// asked is who asks for each extension in that project, and present says
	// that there is one.
	asked   map[string][]string
	present bool

	// active is the patch version of the active PHP, or its minor version
	// when phpv cannot read the patch, and empty when none is active.
	active string

	// read is true once the active PHP was read. The header says nothing of
	// it before.
	read bool
}

// readHeader reads the project of the current folder and the active PHP. A
// folder that has no project, or whose project cannot be read, has no name
// in the header: the tab of the project says why.
func (m Model) readHeader() tea.Cmd {
	return func() tea.Msg {
		var msg headerMsg

		if m.opts.Dir != "" {
			if read, err := composer.ReadProject(m.opts.Dir, ""); err == nil {
				msg.project, msg.present, msg.asked = read.Name, true, m.askers(read)
			}
		}

		active, found, err := m.opts.Versions.Active()
		if err != nil {
			return msg
		}

		msg.read = true
		if found {
			msg.active = cmp.Or(active.Patch, active.Minor)
		}

		return msg
	}
}

// headerLine returns the first line of the frame: the badge of phpv and the
// name of the project, and the active PHP at the right edge. A name that
// does not fit is cut with an ellipsis.
func (m Model) headerLine(width int) string {
	right := m.activePHP()
	badge := m.printed(func(c *console.Console) error { return c.Heading("") })[1]

	name := m.header.project
	if name == "" {
		return m.spread(badge, right, width)
	}

	room := width - console.Width(badge) - 2 - console.Width(right) - minGap
	if room < 1 {
		return m.spread(badge, right, width)
	}

	return m.spread(m.printed(func(c *console.Console) error {
		return c.Heading(ansi.Truncate(name, room, "…"))
	})[1], right, width)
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

// askers returns who asks for each extension of the project that was read, by the
// names that a sentence says. The project itself goes first, so in a language
// whose sentence starts with who asks, its name starts with a capital letter.
func (m Model) askers(read composer.Project) map[string][]string {
	asked := make(map[string][]string, len(read.Extensions))

	for _, extension := range read.Extensions {
		asked[extension.Name] = project.AskerNames(m.text("screen.note_asker_project"), extension.RequiredBy)
	}

	return asked
}
