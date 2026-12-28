package screen

import (
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/screen/window"
)

// wheel does what three presses of ↑ or ↓ do, for a step of the wheel up or
// down, also while the user types in a search. With a question open or while a
// value is edited it does nothing.
func (m Model) wheel(msg tea.MouseMsg) (Model, tea.Cmd) {
	if m.asking() || m.config.Editing() {
		return m, nil
	}

	presses := window.Arrows(msg)
	cmds := make([]tea.Cmd, len(presses))

	for i, press := range presses {
		m, cmds[i] = m.press(press)
	}

	return m, tea.Batch(cmds...)
}

// keysWithMouse returns the keys of the open tab, with the ones of the mouse
// after the ones that move, which every list of keys starts with.
func (m Model) keysWithMouse() []window.Hint {
	// The rows, the pages and the ends, and the scope in Extensions and Settings.
	moving := 3
	if _, ok := m.tab.face(); ok {
		moving = 4
	}

	return m.look().WithMouse(m.keysOfTab(), moving)
}
