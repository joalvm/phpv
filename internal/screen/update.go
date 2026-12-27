package screen

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/screen/config"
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
	next, composerRead := next.startComposer()
	next, configRead := next.startConfig()

	return next.fit(), tea.Batch(cmd, left, read, versionsRead, composerRead, configRead)
}

func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.work.resize(msg.Width)

		return m, nil
	case tea.InterruptMsg:
		return m, tea.Quit
	case tea.KeyPressMsg, tea.PasteMsg, tea.MouseMsg:
		return m.input(msg)
	case headerMsg, reportMsg, overviewMsg, composerMsg, statesMsg:
		return m.read(msg), nil
	case config.NoticeMsg, config.ChangedMsg, config.SaveMsg, againMsg:
		return m.fromConfig(msg)
	case progressMsg, askMsg, finishedMsg, stoppedMsg, removableMsg, removeMsg, composerLineMsg:
		return m.changing(msg)
	case searchDueMsg, foundMsg:
		return m.searched(msg)
	case spinner.TickMsg:
		return m.tick(msg)
	}

	return m.forward(msg)
}

// input takes what the user does: a key, a paste or the mouse.
func (m Model) input(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.press(msg)
	case tea.PasteMsg:
		return m.paste(msg)
	case tea.MouseMsg:
		return m.wheel(msg)
	}

	return m, nil
}

// fromConfig takes what the tabs Extensions and Settings tell the screen: a
// notice to show, changes to save, or that a save wrote something, which leaves
// the reading of Diagnosis behind. It also takes the yes that saves again over a
// php.ini edited by hand.
func (m Model) fromConfig(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case config.NoticeMsg:
		if msg.Read {
			return m.later(&notice{say: msg}), nil
		}

		return m.tell(&notice{say: msg}), nil
	case config.SaveMsg:
		return m.saveChanges(msg)
	case againMsg:
		return msg(m)
	case config.ChangedMsg:
		m.diagnosis.abandon()
	}

	return m, nil
}

// read takes what a read of the header or of a tab found.
func (m Model) read(msg tea.Msg) Model {
	switch msg := msg.(type) {
	case headerMsg:
		m.header = msg
	case reportMsg:
		return m.reported(msg)
	case overviewMsg:
		return m.overviewed(msg)
	case composerMsg:
		return m.gotComposer(msg)
	case statesMsg:
		return m.gotStates(msg)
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
	case composerLineMsg:
		return m.composerSaid(msg)
	}

	return m, nil
}

// forward gives a message that no key and no notice is to every tab: the
// result of a read, a tick of a spinner, a paste.
func (m Model) forward(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd

	m.config, cmd = m.config.Update(msg)

	return m, cmd
}

// tick turns the spinner of every tab that has one.
func (m Model) tick(msg spinner.TickMsg) (Model, tea.Cmd) {
	forwarded, configCmd := m.forward(msg)
	diagnosed, diagnosisCmd := forwarded.tickDiagnosis(msg)
	read, versionsCmd := diagnosed.tickVersions(msg)
	composed, composerCmd := read.tickComposer(msg)
	next, workCmd := composed.tickWork(msg)

	return next, tea.Batch(configCmd, diagnosisCmd, versionsCmd, composerCmd, workCmd)
}

// press applies a key. ctrl+c quits at once, but asks first while Composer
// changes a global package. A question takes its answers and
// nothing else. A message goes away with the key that follows it, and that key
// does its work. While the user types in a search or in a cell, every other
// key belongs to the text.
func (m Model) press(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.quitNow) && !m.composing():
		return m, tea.Quit
	case m.asking():
		return m.answer(msg)
	case key.Matches(msg, m.keys.quitNow):
		return m.quit()
	}

	m.notice = nil

	switch {
	case m.adding():
		return m.pressInAdd(msg)
	case m.typing():
		return m.typeInTab(msg)
	case m.help:
		return m.pressInHelp(msg)
	}

	return m.command(msg)
}

// pressInHelp applies a key while the list of keys is open: ? and esc close
// it, q quits, the keys that scroll move it, and no other key does anything,
// so no key changes what the list hides.
func (m Model) pressInHelp(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.help, m.keys.back):
		m.help = false
	case key.Matches(msg, m.keys.quit):
		return m.quit()
	case key.Matches(msg, m.keys.scroll.rows, m.keys.scroll.pages, m.keys.scroll.ends):
		m.helpScroll = m.helpScroll.moved(msg.String(), len(m.helpLines(m.frameWidth())))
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
		m.help, m.helpScroll = true, scroll{}

		return m, nil
	case key.Matches(msg, m.keys.quit):
		return m.quit()
	}

	return m.pressInTab(msg)
}

// quit quits when no change runs and nothing waits for ctrl+s, and asks first
// otherwise. While Extensions and Settings read what a save wrote, it waits.
func (m Model) quit() (Model, tea.Cmd) {
	switch {
	case m.composing():
		return m.ask(console.Text{Key: "screen.quit_composer"}, confirmQuit(), nil), nil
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
