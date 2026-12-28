package window

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// wheelSteps is how many presses of ↑ or ↓ a step of the wheel does.
const wheelSteps = 3

// Arrows returns the presses of ↑ or ↓ that a step of the wheel up or down
// does, and none for a click, a drag or the horizontal wheel.
func Arrows(msg tea.MouseMsg) []tea.KeyPressMsg {
	arrows := map[tea.MouseButton]rune{tea.MouseWheelUp: tea.KeyUp, tea.MouseWheelDown: tea.KeyDown}

	step, wheeled := msg.(tea.MouseWheelMsg)
	if !wheeled {
		return nil
	}

	arrow, vertical := arrows[step.Button]
	if !vertical {
		return nil
	}

	return slices.Repeat([]tea.KeyPressMsg{{Code: arrow}}, wheelSteps)
}

// WithMouse returns keys with the ones of the mouse after the first moving of
// them, which are the ones that move, that every list of keys starts with.
func (l Look) WithMouse(keys []Hint, moving int) []Hint {
	mouse := []Hint{
		{Key: l.Text("screen.name_wheel"), Word: l.Text("screen.key_wheel")},
		{Key: l.Text("screen.name_select"), Word: l.Text("screen.key_select")},
	}

	return slices.Insert(keys, min(moving, len(keys)), mouse...)
}
