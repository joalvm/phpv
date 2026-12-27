package syncwindow

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/project"
	"github.com/joalvm/phpv/internal/screen/config"
	"github.com/joalvm/phpv/internal/screen/window"
)

// Update applies a message: a key, the size of the terminal, what the tabs tell
// the window or the result of their read. After it, what waits above the footer
// takes its turn and the tabs have the room that the frame leaves them.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	next.strip, _ = next.strip.Relay(window.Work{})

	return next.fit(), cmd
}

func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height

		return m, nil
	case tea.InterruptMsg:
		return m, tea.Quit
	case tea.KeyPressMsg:
		return m.press(msg)
	case tea.MouseMsg:
		return m.wheel(msg)
	case window.NoticeMsg:
		return m.noticed(msg), nil
	case config.LoadedMsg:
		return m.loaded(msg)
	}

	return m.forward(msg)
}

// forward gives the tabs a message of theirs: a tick, a paste or a key.
func (m Model) forward(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd

	m.config, cmd = m.config.Update(msg)

	return m, cmd
}

// loaded gives the tabs what a read of the layers found, and tells what the
// project does not get and no row says, and after it the php.ini that are
// behind the layers.
func (m Model) loaded(msg config.LoadedMsg) (Model, tea.Cmd) {
	next, read := m.forward(msg)
	next = next.warned()

	var stale tea.Cmd

	next.config, stale = next.config.Warn()

	return next, tea.Batch(read, stale)
}

// noticed shows what a part of the window tells above the footer.
func (m Model) noticed(msg window.NoticeMsg) Model {
	if msg.Read {
		m.strip = m.strip.Later(&window.Notice{Say: msg})
	} else {
		m.strip = m.strip.Tell(&window.Notice{Say: msg})
	}

	return m
}

// warned returns the window with the first warning of the project that is no
// row above the footer, and how many more phpv sync --check gives.
func (m Model) warned() Model {
	var printers []func(*console.Console) error

	for _, print := range project.Warnings(m.opts.Translator, m.opts.Report) {
		if len(window.WithoutBlankTop(m.look().Printed(print))) > 0 {
			printers = append(printers, print)
		}
	}

	if len(printers) == 0 {
		return m
	}

	lines := m.look().Printed(func(out *console.Console) error {
		more := len(printers) - 1
		if err := printers[0](out); err != nil || more == 0 {
			return err
		}

		return out.Aside(m.opts.Translator.Plural("screen.sync_more_notices", more), more)
	})
	m.strip = m.strip.Tell(&window.Notice{Printed: window.WithoutBlankTop(lines)})

	return m
}

// press applies a key. ctrl+c quits. A message goes away with the key that
// follows it, and that key does its work. While the user types in a search or
// in a cell, every other key belongs to the text.
func (m Model) press(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	if key.Matches(msg, m.keys.QuitNow) {
		return m, tea.Quit
	}

	m.strip = m.strip.Clear()

	switch {
	case m.config.Typing():
		return m.forward(msg)
	case m.help.Open:
		return m.pressInHelp(msg)
	}

	return m.command(msg)
}

// pressInHelp applies a key while the list of keys is open: q quits, and the
// list takes any other.
func (m Model) pressInHelp(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	if key.Matches(msg, m.keys.Quit) {
		return m, tea.Quit
	}

	m.help = m.help.Press(msg, len(m.helpLines(m.frameWidth())))

	return m, nil
}

// command applies a key of the window, and gives any other to the tab.
func (m Model) command(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.next, m.keys.previous):
		return m.show(other(m.tab))
	case key.Matches(msg, m.keys.numbers):
		return m.show(config.Face(msg.String()[0] - '1'))
	case key.Matches(msg, m.keys.Help):
		m.help = m.help.Opened()

		return m, nil
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	}

	return m.forward(msg)
}

// show opens the tab face, which reads again when its last read failed.
func (m Model) show(face config.Face) (Model, tea.Cmd) {
	m.tab = face

	var cmd tea.Cmd

	m.config, cmd = m.config.Show(face).Start()

	return m, cmd
}

// other returns the other tab of the two.
func other(face config.Face) config.Face {
	if face == config.Extensions {
		return config.Settings
	}

	return config.Extensions
}

// wheel does what three presses of ↑ or ↓ do, for a step of the wheel up or
// down, also while the user types in a search. While a value is edited it does
// nothing.
func (m Model) wheel(msg tea.MouseMsg) (Model, tea.Cmd) {
	if m.config.Editing() {
		return m, nil
	}

	presses := window.Arrows(msg)
	cmds := make([]tea.Cmd, len(presses))

	for i, press := range presses {
		m, cmds[i] = m.press(press)
	}

	return m, tea.Batch(cmds...)
}
