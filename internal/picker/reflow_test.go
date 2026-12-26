package picker

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestTrail_FollowsTheCursorAsATerminalDoes(t *testing.T) {
	t.Parallel()

	for _, input := range []string{
		"ab\r\ncd",
		"ab\r\ncd\r\nef\x1b[2AX",
		"ab\r\x1b[2Bz",
		"abcd\x1b[3D\x1b[1CX",
		"abcd\x1b[2GX",
		"\x1b[1;36m┌ ¿Qué? ─┐\x1b[0m\r\n│\x1b[4C│",
		"\x1b[?25l\x1b[?2004hab\x1b[J\x1b[K",
	} {
		term := newEmulator(40)
		term.write([]byte(input))

		trail := &trail{out: &bytes.Buffer{}}
		if _, err := trail.Write([]byte(input)); err != nil {
			t.Fatal(err)
		}

		if trail.row != term.row || trail.col != term.col {
			t.Errorf("after %q the trail has the cursor at %d,%d, and a terminal at %d,%d", input, trail.row, trail.col, term.row, term.col)
		}
	}
}

func TestReflow_ErasesABoxThatANarrowerTerminalBroke(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	opts := extensionsBox(t)
	opts.Stdout = &out
	m := newModel(opts, choiceSeveral)

	sized := func(width int) string {
		size := tea.WindowSizeMsg{Width: width, Height: 24}

		out.Reset()
		m.reflow(m, size)

		written := out.String()

		m.Update(size)

		return written
	}

	if got := sized(80); got != "" {
		t.Errorf("before the box is drawn its size wrote %q, want nothing", got)
	}

	// Bubble Tea leaves the cursor at the start of the last row.
	lines := strings.Split(m.View().Content, "\n")
	if _, err := m.trail.Write([]byte(strings.Join(lines, "\r\n") + "\r")); err != nil {
		t.Fatal(err)
	}

	if got := sized(100); got != "" {
		t.Errorf("a wider terminal, which breaks no line, wrote %q, want nothing", got)
	}

	// In 50 columns, a line of 79 takes two rows, and so do the detail and the
	// keys, whose second row is below the cursor.
	above := len(lines) - 1
	broken := len(slices.DeleteFunc(slices.Clone(lines[:above]), func(line string) bool { return len([]rune(line)) <= 50 }))

	want := "\r" + ansi.CursorUp(above+broken) + ansi.EraseScreenBelow + strings.Repeat("\n", above)
	if got := sized(50); got != want {
		t.Errorf("a narrower terminal wrote %q, want %q", got, want)
	}

	if got := sized(40); got != "" {
		t.Errorf("a narrower terminal before the box is drawn again wrote %q, want nothing", got)
	}
}

func TestReflow_LeavesABoxWhoseLinesEndWithoutAReturn(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	opts := extensionsBox(t)
	opts.Stdout = &out
	m := newModel(opts, choiceSeveral)

	// Bubble Tea ends the lines so when the keys come from no terminal, and may
	// draw the box before it says the size.
	drawn := m.View().Content
	if _, err := m.trail.Write([]byte(drawn)); err != nil {
		t.Fatal(err)
	}

	m.reflow(m, tea.WindowSizeMsg{Width: 80, Height: 24})

	if got := out.String(); got != drawn {
		t.Errorf("a size that breaks no line wrote %q after the box, want nothing", strings.TrimPrefix(got, drawn))
	}
}
