package screen

import (
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/screen/window"
)

// composerWork is a change of the tab Composer while it runs: one that
// Composer makes to a global package, or the removal of Composer itself.
type composerWork struct {
	// row is the id of the row that changes, and state the key of what it says
	// meanwhile.
	row, state string

	// name is the global package that Composer changes, and says the key of the
	// text that tells so, or "" for a change that Composer does not make.
	name, says string

	// adds is true when Composer adds the package, whose row shows meanwhile,
	// back is where the cursor returns if it cannot, and version and commands
	// are what it installed, which the change writes before it ends.
	adds     bool
	back     string
	version  string
	commands []string
}

// newComposerWork returns the change that Composer makes to the global package
// name.
func newComposerWork(name, state, says string) *composerWork {
	return &composerWork{row: packagePrefix + name, state: state, name: name, says: says}
}

// startComposerWork runs change as the change of the screen, which work shows
// on its row and under the list, and which phpv never stops halfway.
func (m Model) startComposerWork(work *composerWork, change window.Run) (Model, tea.Cmd) {
	setup := m.setup()
	setup.Cancelable = false

	m, cmd := m.run([]string{work.row}, setup, change)
	m.work.composer = work

	return m, cmd
}

// composing reports whether Composer is changing a global package, which phpv
// never stops halfway.
func (m Model) composing() bool {
	return !m.work.Cancelable()
}

// confirmQuit returns what a yes sends to quit once the change that runs ends.
func confirmQuit() tea.Cmd {
	return func() tea.Msg {
		return againMsg(func(m Model) (Model, tea.Cmd) {
			m.leaving = true

			return m, nil
		})
	}
}

// changingState returns what the row of id says while the tab changes it.
func (m Model) changingState(id string) (console.Cell, bool) {
	work := m.work.composer
	if work == nil || work.row != id {
		return console.Cell{}, false
	}

	return console.Cell{Text: m.text(work.state)}, true
}

// workingLines returns what takes the place of the text of the row that
// Composer changes: what Composer does, with which PHP, and the last line that
// it said, which the frame cuts at the width of the terminal.
func (m Model) workingLines() []string {
	row, onRow := m.composer.list.Current()
	if !m.composing() || !onRow || row.ID != m.work.composer.row || m.hidesText() {
		return nil
	}

	work := m.work.composer
	text := m.text(work.says, work.name, m.header.active)
	lines := m.fitted([]string{indentation + text}, m.frameWidth())

	if m.work.Said != "" {
		lines = append(lines, indentation+m.work.Said)
	}

	for i, line := range lines {
		lines[i] = m.paint(console.ToneFaint, line)
	}

	return append([]string{""}, lines...)
}
