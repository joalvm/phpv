package screen

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
)

// turnOn does what Enter does on the box of extensions: it turns on, in the
// global configuration, the extensions that are marked, and leaves every other one
// as it is. With none marked it does nothing.
func (m Model) turnOn() (Model, tea.Cmd) {
	p := m.project

	names := p.report.Left(p.box).Marked
	if len(names) == 0 {
		return m, nil
	}

	report, unmarked, force := p.report, p.report.Unmarked(p.box), m.opts.Force

	return m.starting(names, func(ctx context.Context, out *console.Console) error {
		return m.panel(out).Apply(ctx, report, unmarked, force)
	})
}

// choose does what Enter does on the choice of PHP: it goes on with the PHP that
// is active, and installs or updates and activates any other. The choice stays
// open while the change runs, and the tab closes it when the change ends and
// reads the project again with the new PHP.
func (m Model) choose() (Model, tea.Cmd) {
	p := m.project
	row := p.phpBox.Cursor()

	if p.choice.Active(row) {
		m.project.choosing = false

		return m, nil
	}

	choice := p.choice

	return m.starting([]string{choice.Minor(row)}, func(ctx context.Context, out *console.Console) error {
		return m.panel(out).Change(ctx, choice, row)
	})
}

// starting runs change as the work of the tab Project, which shows it on the rows
// that it names.
func (m Model) starting(rows []string, change func(ctx context.Context, out *console.Console) error) (Model, tea.Cmd) {
	started, cmd := m.start(rows, change)
	started.project.job = started.work.job

	return started, cmd
}
