package screen

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/screen/matrix"
)

// Update applies a message: a key, the size of the terminal, what a tab
// tells the screen, or the result of a read. After it, the tab of diagnosis
// reads if it is due, and every tab has the room that the frame leaves it.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return m.step(msg)
}

// step is Update with the model that it returns left as the model of the
// screen. The screen that waited for a change to end to quit does it here.
func (m Model) step(msg tea.Msg) (Model, tea.Cmd) {
	next, cmd := m.update(msg)
	next, left := next.leave()
	next, read := next.relay().startRead()
	next, versionsRead := next.startVersions()
	next, projectRead := next.startProject()
	next, matrixRead := next.startMatrix()

	return next.fit(), tea.Batch(cmd, left, read, versionsRead, projectRead, matrixRead)
}

func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.work.resize(msg.Width)

		return m, nil
	case tea.InterruptMsg:
		return m, tea.Quit
	case tea.KeyPressMsg:
		return m.press(msg)
	case headerMsg, reportMsg, overviewMsg:
		return m.read(msg), nil
	case projectMsg:
		return m.projected(msg)
	case offerMsg:
		return m.offered(msg), nil
	case matrix.NoticeMsg, matrix.FailedMsg, matrix.ChangedMsg, matrix.ApplyMsg, againMsg:
		return m.fromMatrix(msg)
	case progressMsg, askMsg, finishedMsg, stoppedMsg, removableMsg, removeMsg:
		return m.changing(msg)
	case spinner.TickMsg:
		return m.tick(msg)
	}

	return m.forward(msg)
}

// fromMatrix takes what the matrix tells the screen: a notice to show, changes
// to apply, that it wrote a layer, which leaves the readings of Diagnosis and
// Project behind, or that it could not read the layers. That ends a screen that
// opened on them; any other shows it in their tabs, and the rest works. It also
// takes the yes that saves again over a php.ini edited by hand.
func (m Model) fromMatrix(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case matrix.NoticeMsg:
		return m.tell(&notice{say: msg}), nil
	case matrix.ApplyMsg:
		return m.apply(msg)
	case againMsg:
		return msg(m)
	case matrix.FailedMsg:
		if _, opened := m.opts.Open.face(); !opened {
			return m, nil
		}

		m.err = msg.Err

		return m, tea.Quit
	case matrix.ChangedMsg:
		m.diagnosis = m.diagnosis.abandon()
		m.project = m.project.abandon()
	}

	return m, nil
}

// read takes what a read of the header, of Diagnosis or of Versions found. What
// the header read of the project goes to the matrix, which says in its box who
// asks for each extension.
func (m Model) read(msg tea.Msg) Model {
	switch msg := msg.(type) {
	case headerMsg:
		m.header = msg
		m.matrix = m.matrix.Know(matrix.Project{Present: msg.present, Asked: msg.asked})
	case reportMsg:
		return m.reported(msg)
	case overviewMsg:
		return m.overviewed(msg)
	}

	return m
}

// changing takes what a change of versions that runs tells, or the key that
// asks to remove a version.
func (m Model) changing(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case progressMsg, askMsg:
		return m.heard(msg)
	case finishedMsg:
		return m.finished(msg)
	case stoppedMsg:
		m.leaving = true
	case removableMsg:
		return m.askRemove(msg), nil
	case removeMsg:
		return m.remove(msg.minor)
	}

	return m, nil
}

// forward gives a message that no key and no notice is to every tab: the
// result of a read, a tick of a spinner, a paste.
func (m Model) forward(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd

	m.matrix, cmd = m.matrix.Update(msg)

	return m, cmd
}

// tick turns the spinner of every tab that has one.
func (m Model) tick(msg spinner.TickMsg) (Model, tea.Cmd) {
	forwarded, matrixCmd := m.forward(msg)
	diagnosed, diagnosisCmd := forwarded.tickDiagnosis(msg)
	read, versionsCmd := diagnosed.tickVersions(msg)
	projected, projectCmd := read.tickProject(msg)
	next, workCmd := projected.tickWork(msg)

	return next, tea.Batch(matrixCmd, diagnosisCmd, versionsCmd, projectCmd, workCmd)
}

// press applies a key. ctrl+c quits at once. A question takes its answers and
// nothing else. A message goes away with the key that follows it, and that key
// does its work. While the user types in a search or in a cell, every other
// key belongs to the text.
func (m Model) press(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.quitNow):
		return m, tea.Quit
	case m.asking():
		return m.answer(msg)
	}

	m.notice = nil

	switch {
	case m.typing():
		return m.forward(msg)
	case m.help:
		return m.pressInHelp(msg)
	}

	return m.command(msg)
}

// pressInHelp applies a key while the list of keys is open: ? and esc close
// it, q quits, and no other key does anything, so no key changes what the list
// hides.
func (m Model) pressInHelp(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.help, m.keys.back):
		m.help = false
	case key.Matches(msg, m.keys.quit):
		return m.quit()
	}

	return m, nil
}

// command applies a key of the screen, and gives any other to the tab.
func (m Model) command(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.next):
		return m.show(m.tab.next()), nil
	case key.Matches(msg, m.keys.previous):
		return m.show(m.tab.previous()), nil
	case key.Matches(msg, m.keys.numbers):
		return m.show(numberTab(msg.String())), nil
	case key.Matches(msg, m.keys.help):
		m.help = true

		return m, nil
	case key.Matches(msg, m.keys.quit):
		return m.quit()
	}

	return m.pressInTab(msg)
}

// quit quits when no change runs and nothing waits for ctrl+s, and asks first
// otherwise. While the matrix reads the layers that a change wrote, it waits.
func (m Model) quit() (Model, tea.Cmd) {
	switch {
	case m.work.job != nil:
		return m.ask(console.Text{Key: "screen.quit_working"}, m.work.job.stopping(), nil), nil
	case m.working():
		m.leaving = true

		return m, nil
	}

	count := m.pending()
	if count == 0 {
		return m, tea.Quit
	}

	return m.ask(console.Text{Key: m.opts.Translator.Plural("screen.quit_pending", count), Args: []any{count}}, tea.Quit, nil), nil
}

// leave quits the screen that waited for the change that ran, once it has ended.
// That still asks about the changes that wait for ctrl+s, and a user who stays
// sees what the machine has now.
func (m Model) leave() (Model, tea.Cmd) {
	if !m.leaving || m.working() {
		return m, nil
	}

	m.leaving = false

	return m.quit()
}
