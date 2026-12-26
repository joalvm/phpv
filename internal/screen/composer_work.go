package screen

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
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

	// lines holds the last line that Composer said and that the screen has not
	// taken, and last is the last one that it took.
	lines chan string
	last  string
}

// composerLineMsg is a line that Composer said during work.
type composerLineMsg struct {
	work *composerWork
	line string
}

// newComposerWork returns the change that Composer makes to the global package
// name.
func newComposerWork(name, state, says string) *composerWork {
	return &composerWork{row: packagePrefix + name, state: state, name: name, says: says, lines: make(chan string, 1)}
}

// keep keeps line as the last one that Composer said: the one that the screen
// did not take yet is dropped.
func (w *composerWork) keep(line string) {
	for {
		select {
		case w.lines <- line:
			return
		default:
		}

		select {
		case <-w.lines:
		default:
		}
	}
}

// listen waits for the next line that Composer says, until the change of j
// ends.
func (w *composerWork) listen(j *job) tea.Cmd {
	return func() tea.Msg {
		select {
		case line := <-w.lines:
			return composerLineMsg{work: w, line: line}
		case <-j.done:
			return nil
		case <-j.ctx.Done():
			return nil
		}
	}
}

// startComposerWork runs change as the change of the screen, which work shows
// on its row and under the list.
func (m Model) startComposerWork(
	work *composerWork,
	change func(ctx context.Context, out *console.Console) error,
) (Model, tea.Cmd) {
	m, cmd := m.start([]string{work.row}, change)
	m.work.composer = work

	return m, tea.Batch(cmd, work.listen(m.work.job))
}

// composerSaid takes a line of the change that runs, and waits for the next.
func (m Model) composerSaid(msg composerLineMsg) (Model, tea.Cmd) {
	if msg.work != m.work.composer {
		return m, nil
	}

	msg.work.last = strings.TrimSpace(msg.line)

	return m, msg.work.listen(m.work.job)
}

// composing reports whether Composer is changing a global package, which phpv
// never stops halfway.
func (m Model) composing() bool {
	return m.work.composer != nil && m.work.composer.says != ""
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

	if work.last != "" {
		lines = append(lines, indentation+work.last)
	}

	for i, line := range lines {
		lines[i] = m.paint(console.ToneFaint, line)
	}

	return append([]string{""}, lines...)
}
