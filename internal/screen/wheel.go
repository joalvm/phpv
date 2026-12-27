package screen

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/screen/config"
)

// wheelSteps is how many presses of ↑ or ↓ a step of the wheel does.
const wheelSteps = 3

// wheel does what wheelSteps presses of ↑ or ↓ do, for a step of the wheel up
// or down, also while the user types in a search. With a question open or
// while a value is edited it does nothing, and neither do a click, a drag or
// the horizontal wheel.
func (m Model) wheel(msg tea.MouseMsg) (Model, tea.Cmd) {
	arrows := map[tea.MouseButton]rune{tea.MouseWheelUp: tea.KeyUp, tea.MouseWheelDown: tea.KeyDown}

	step, wheeled := msg.(tea.MouseWheelMsg)
	if !wheeled || m.asking() || m.config.Editing() {
		return m, nil
	}

	arrow, vertical := arrows[step.Button]
	if !vertical {
		return m, nil
	}

	cmds := make([]tea.Cmd, wheelSteps)
	for i := range cmds {
		m, cmds[i] = m.press(tea.KeyPressMsg{Code: arrow})
	}

	return m, tea.Batch(cmds...)
}

// keysWithMouse returns the keys of the open tab, with the ones of the mouse
// after the ones that move, which every list of keys starts with.
func (m Model) keysWithMouse() []config.Hint {
	// The rows, the pages and the ends, and the scope in Extensions and Settings.
	moving := 3
	if _, ok := m.tab.face(); ok {
		moving = 4
	}

	mouse := []config.Hint{
		{Key: m.text("screen.name_wheel"), Word: m.text("screen.key_wheel")},
		{Key: m.text("screen.name_select"), Word: m.text("screen.key_select")},
	}

	return slices.Insert(m.keysOfTab(), moving, mouse...)
}
