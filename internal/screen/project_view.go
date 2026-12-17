package screen

import (
	"errors"
	"slices"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/picker"
	"github.com/joalvm/phpv/internal/project"
	"github.com/joalvm/phpv/internal/screen/matrix"
)

const (
	// boxFrame is the rows that a box of the tab takes beside its own rows: the
	// top and the bottom of its frame, and the titles of the columns of the
	// extensions or the line of detail of the choice of PHP.
	boxFrame = 3

	// choiceBeside is what the state column of the choice of PHP keeps beside the
	// bar of a change: the percentage, which is at most 100 %, a space, and the room
	// that the approved screen leaves after it.
	choiceBeside = 10
)

// projectBody returns the rows of the tab: the spinner while the first read runs,
// the lines of the project with the box of its extensions or the choice of PHP
// under them, the error of a project that cannot be read, or what a folder with
// no project says.
func (m Model) projectBody() []string {
	p := m.project

	switch {
	case p.err != nil:
		return m.projectProblem(p.err)
	case !p.loaded && p.reading:
		return []string{m.spinning("screen.loading_project")}
	case !p.loaded:
		return nil
	}

	lines := append(slices.Clone(p.head), "")

	switch {
	case p.offering:
		return append(lines, m.spinning("screen.loading_releases"))
	case p.choosing:
		return slices.Concat(lines, m.choiceLines())
	}

	return slices.Concat(lines, m.extensionLines())
}

// spinning returns the line of the spinner of the tab with the text of key.
func (m Model) spinning(key string) string {
	return indentation + m.project.spinner.View() + " " + m.text(key)
}

// runs reports whether the change that runs is one that this tab started.
func (m Model) runs() bool {
	return m.working() && m.work.job == m.project.job
}

// extensionLines returns the box of the extensions, with the spinner in the place
// of what the rows that are being turned on say.
func (m Model) extensionLines() []string {
	box := m.project.box

	if m.runs() {
		for _, row := range box.Marked() {
			box = box.Replace(row, console.Cell{Text: m.work.spinner.View()})
		}
	}

	return box.Lines()
}

// choiceBox returns the box of the choice of PHP with the word of the active PHP
// in bold, as the tables of the screen say a state, which the box of phpv sync
// does not: its drawing has it in the plain tone of its color.
func (m Model) choiceBox(choice project.Choice) picker.Box {
	box := choice.Box(m.opts.Color)
	active := m.statePaint(console.Active(), m.text(console.Active().Key()))

	for row := range box.Len() {
		if choice.Active(row) {
			box = box.Replace(row, console.Cell{Text: active})
		}
	}

	return box
}

// choiceLines returns the box of the choice of PHP and the line of detail under
// it, with the bar of the change in the place of the state of the version that the
// change installs.
func (m Model) choiceLines() []string {
	p := m.project
	box := p.phpBox

	if m.runs() {
		bar := console.Cell{Text: m.changeBar(max(box.Width(columnState)-choiceBeside, 0))}

		for row := range box.Len() {
			if p.choice.Minor(row) == m.work.rows[0] {
				box = box.Replace(row, bar)
			}
		}
	}

	return append(box.Lines(), box.Detail())
}

// projectProblem returns what the tab says in place of the project: that the
// folder is none, naming the two files that make one, or the error of the read
// with its hint.
func (m Model) projectProblem(err error) []string {
	width := m.frameWidth()

	if _, none := errors.AsType[*composer.ProjectMissingError](err); none {
		return m.fitted([]string{indentation + m.text("screen.project_none")}, width)
	}

	return m.fitted(withoutBlankTop(m.messageLines(matrix.NoticeMsg{Err: err}, width)), width)
}

// withoutBlankTop returns lines without the empty line that a block of a command
// starts with.
func withoutBlankTop(lines []string) []string {
	if len(lines) > 0 && lines[0] == "" {
		return lines[1:]
	}

	return lines
}

// fitProject gives the tab the room that the frame leaves it: its lines of the
// project, which wrap to the width of the terminal, and the rows that its boxes
// have under them. Both boxes follow the terminal while they are open.
func (m Model) fitProject(room int) Model {
	p := m.project
	if !p.loaded {
		p.head = nil
		m.project = p

		return m
	}

	lines := m.printed(func(c *console.Console) error { return m.panel(c).Header(p.report) })
	p.head = m.fitted(withoutBlankTop(lines), m.frameWidth())

	rows := room - len(p.head) - 1 - boxFrame
	p.box = p.box.Fit(m.width, rows)
	p.phpBox = p.phpBox.Fit(m.width, rows)
	m.project = p

	return m
}
