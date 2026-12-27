package syncwindow

import (
	"slices"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/project"
	"github.com/joalvm/phpv/internal/screen/window"
)

// head returns the rows above the body in at most room rows: the title and the
// rows of the header that phpv sync prints, and then the tabs with the line
// under the open one. In a low window the rows of the header give way first,
// from the bottom, and then the tabs; the title stays.
func (m Model) head(width, room int) []string {
	printed := window.WithoutBlankTop(m.look().Printed(func(out *console.Console) error {
		return project.PrintHeader(out, m.opts.Translator, m.opts.Report)
	}))

	tabs, mark := m.look().Tabs([]string{m.text("screen.tab_extensions"), m.text("screen.tab_settings")}, int(m.tab), width)
	title, rows, below := printed[:1], printed[1:], []string{"", tabs, mark}

	rows = rows[:min(len(rows), max(room-len(title)-len(below), 0))]
	if len(title)+len(below) > room {
		return title
	}

	return slices.Concat(title, rows, below)
}
