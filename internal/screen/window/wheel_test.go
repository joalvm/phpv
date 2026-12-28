package window

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/google/go-cmp/cmp"
)

func TestArrows_AStepOfTheWheelIsThreeArrows(t *testing.T) {
	t.Parallel()

	down := tea.KeyPressMsg{Code: tea.KeyDown}

	if diff := cmp.Diff([]tea.KeyPressMsg{down, down, down}, Arrows(tea.MouseWheelMsg{Button: tea.MouseWheelDown})); diff != "" {
		t.Errorf("a step down mismatch (-want +got):\n%s", diff)
	}

	others := []tea.MouseMsg{
		tea.MouseWheelMsg{Button: tea.MouseWheelLeft},
		tea.MouseClickMsg{Button: tea.MouseLeft},
	}
	for _, msg := range others {
		if got := Arrows(msg); len(got) != 0 {
			t.Errorf("Arrows(%v) = %v, want none", msg, got)
		}
	}
}

func TestWithMouse_PutsTheMouseAfterTheKeysThatMove(t *testing.T) {
	t.Parallel()

	got := lookOf(t, "en").WithMouse([]Hint{{Key: "up"}, {Key: "enter"}}, 1)
	if len(got) != 4 || got[0].Key != "up" || got[3].Key != "enter" {
		t.Errorf("WithMouse() = %v, want the two of the mouse between up and enter", got)
	}
}
