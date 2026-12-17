package picker

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestRender_AfterChoosingSeveralTheBoxKeepsOnlyTheMarkedRows(t *testing.T) {
	t.Parallel()

	m := resized(extensionsBox(t), choiceSeveral, 80, 24)
	play(m, "down", "space", "enter")

	want := strings.Join([]string{
		" ┌ Which extensions do I turn on? ────────────────────────────────────────────┐",
		" │ gd                                                                         │",
		" └────────────────────────────────────────────────────────────────────────────┘",
		"",
	}, "\n")

	if got := m.render(); got != want {
		t.Errorf("the last drawing differs (-want +got):\n%s", cmp.Diff(want, got))
	}
}

func TestRender_AfterChoosingOneTheBoxKeepsTheChosenRow(t *testing.T) {
	t.Parallel()

	m := resized(phpBox(t), choiceOne, 80, 24)
	play(m, "up", "up", "enter")

	want := strings.Join([]string{
		" ┌ Which PHP do you use in this project? ─────────────────────────────────────┐",
		" │ PHP 8.5                                                                    │",
		" └────────────────────────────────────────────────────────────────────────────┘",
		"",
	}, "\n")

	if got := m.render(); got != want {
		t.Errorf("the last drawing differs (-want +got):\n%s", cmp.Diff(want, got))
	}
}

func TestRender_AfterAnythingButChoosingTheBoxIsGone(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		choose choice
		keys   []string
	}{
		{name: "esc_choosing_one", choose: choiceOne, keys: []string{"esc"}},
		{name: "esc_choosing_several", choose: choiceSeveral, keys: []string{"space", "esc"}},
		{name: "enter_with_none_marked", choose: choiceSeveral, keys: []string{"a", "enter"}},
		{name: "the_extra_key_choosing_one", choose: choiceOne, keys: []string{"v"}},
		{name: "the_extra_key_choosing_several", choose: choiceSeveral, keys: []string{"v"}},
		{name: "ctrl_c", choose: choiceSeveral, keys: []string{"ctrl+c"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := resized(extensionsBox(t), tc.choose, 80, 24)
			play(m, tc.keys...)

			if got := m.render(); got != "" {
				t.Errorf("after %v the view is %q, want nothing", tc.keys, got)
			}
		})
	}
}

func TestRender_TheLastDrawingHasDimLinesAndPlainText(t *testing.T) {
	t.Parallel()

	opts := extensionsBox(t)
	opts.Color = true

	m := resized(opts, choiceSeveral, 80, 24)
	play(m, "enter")

	want := strings.Join([]string{
		" \x1b[2;90m┌\x1b[0m Which extensions do I turn on? \x1b[2;90m────────────────────────────────────────────┐\x1b[0m",
		" \x1b[2;90m│\x1b[0m gd                                                                         \x1b[2;90m│\x1b[0m",
		" \x1b[2;90m│\x1b[0m intl                                                                       \x1b[2;90m│\x1b[0m",
		" \x1b[2;90m└────────────────────────────────────────────────────────────────────────────┘\x1b[0m",
		"",
	}, "\n")

	if got := m.render(); got != want {
		t.Errorf("the last drawing differs (-want +got):\n%s", cmp.Diff(want, got))
	}
}

func TestView_StaysInTheLineOfTheTerminal(t *testing.T) {
	t.Parallel()

	m := resized(extensionsBox(t), choiceSeveral, 80, 24)

	view := m.View()
	if view.AltScreen {
		t.Error("the box asks for the alternate screen, want it drawn in place")
	}

	if view.Content != m.render() {
		t.Errorf("the view holds %q, want what the model renders", view.Content)
	}

	if view.Cursor != nil {
		t.Errorf("the view places the cursor at %v, want it hidden while the box is open", view.Cursor)
	}
}
