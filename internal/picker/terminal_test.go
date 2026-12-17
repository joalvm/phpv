package picker

import (
	"io"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/google/go-cmp/cmp"
)

// testWait bounds every wait of these tests. A wait runs out only when the
// box does not draw what it should, never because the machine is slow.
const testWait = 10 * time.Second

// printedBefore is what a command prints before it opens a box.
const printedBefore = "phpv sync\r\n\r\nThe project asks for three extensions.\r\n"

// session is a box that runs in a real Bubble Tea program, over a terminal
// that follows the bytes the program writes. The program gets the keys by
// message, as the screen of phpini does, and a second model gets the same
// keys to say what the box should show.
type session struct {
	t       *testing.T
	program *teatest.TestModel
	term    *emulator
	want    *model
	printed []string
}

// startSession opens a box of opts in a terminal of width by height, with
// what a command printed above it, and returns it once it shows its first
// drawing.
func startSession(t *testing.T, opts Options, choose choice, width, height int) *session {
	t.Helper()

	colors := colorprofile.Ascii
	if opts.Color {
		colors = colorprofile.ANSI
	}

	s := &session{
		t: t,
		program: teatest.NewTestModel(t, newModel(opts, choose),
			teatest.WithInitialTermSize(width, height),
			teatest.WithProgramOptions(tea.WithColorProfile(colors))),
		term:    newBoxEmulator(width),
		want:    resized(opts, choose, width, height),
		printed: []string{"phpv sync", "", "The project asks for three extensions."},
	}

	s.term.write([]byte(printedBefore))
	s.waitForTheBox()

	return s
}

// send sends the keys to the box and waits until it shows what the second
// model shows for them.
func (s *session) send(keys ...string) {
	s.t.Helper()

	for _, name := range keys {
		s.program.Send(press(name))
		play(s.want, name)
		s.waitForTheBox()
	}
}

// resize tells the box that the terminal has a new size and waits until it
// shows what the second model shows for it. The terminal does not reflow
// what it already showed, as a real one does.
func (s *session) resize(width, height int) {
	s.t.Helper()

	s.term.width = width
	s.program.Send(tea.WindowSizeMsg{Width: width, Height: height})
	s.want.Update(tea.WindowSizeMsg{Width: width, Height: height})
	s.waitForTheBox()
}

// waitForTheBox waits until the terminal shows what a command printed and
// the box that the second model draws.
func (s *session) waitForTheBox() {
	s.t.Helper()

	s.waitFor(trimmed(slices.Concat(s.printed, s.drawing())))
}

// drawing returns the lines that the second model draws, without the
// sequences of color, because the terminal shows text.
func (s *session) drawing() []string {
	lines := shown(s.want)
	for i, line := range lines {
		lines[i] = sgr.ReplaceAllString(line, "")
	}

	return lines
}

// waitFor waits until the rows of the terminal are want.
func (s *session) waitFor(want []string) {
	s.t.Helper()

	deadline := time.After(testWait)
	tick := time.NewTicker(5 * time.Millisecond)

	defer tick.Stop()

	for {
		s.drain()

		diff := cmp.Diff(want, s.term.screen())
		if diff == "" {
			return
		}

		select {
		case <-tick.C:
		case <-deadline:
			s.t.Fatalf("the terminal does not show what it should (-want +got):\n%s", diff)
		}
	}
}

// drain gives the terminal what the program has written since the last
// time.
func (s *session) drain() {
	s.t.Helper()

	data, err := io.ReadAll(s.program.Output())
	if err != nil {
		s.t.Fatalf("read the output of the program: %v", err)
	}

	s.term.write(data)
}

// finish waits for the program to end, gives the terminal the rest of what
// it wrote, and returns the model it ended with.
func (s *session) finish() *model {
	s.t.Helper()

	final, ok := s.program.FinalModel(s.t, teatest.WithFinalTimeout(testWait)).(*model)
	if !ok {
		s.t.Fatal("the final model is not the model of the box")
	}

	s.drain()

	if len(s.term.unknown) != 0 {
		s.t.Errorf("the program wrote sequences that the terminal does not follow: %q", s.term.unknown)
	}

	return final
}

// cursorAt checks that the cursor of the terminal is at the start of a row
// and shows.
func (s *session) cursorAt(row int) {
	s.t.Helper()

	if s.term.row != row || s.term.col != 0 || s.term.hidden {
		s.t.Errorf("the cursor is at %d,%d, hidden %v, want the start of row %d, shown", s.term.row, s.term.col, s.term.hidden, row)
	}
}

func TestProgram_RedrawsTheBoxInPlaceBelowWhatWasPrinted(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		color bool
	}{{name: "without color"}, {name: "with color", color: true}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			opts := extensionsBox(t)
			opts.Color = tc.color

			s := startSession(t, opts, choiceSeveral, 80, 24)

			if !s.term.hidden {
				t.Error("the cursor shows while the box waits for a key")
			}

			s.send("down", "space", "a", "up", "down", "down", "down", "a", "a", "up", "up", "up")
			s.send("enter")
			s.finish()
		})
	}
}

func TestProgram_TheLastDrawingStaysAndTheCursorEndsBelowIt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		build  func(*testing.T) (Options, choice)
		before []string
	}{
		{
			name: "several",
			build: func(t *testing.T) (Options, choice) {
				t.Helper()

				return extensionsBox(t), choiceSeveral
			},
			before: []string{"down", "space"},
		},
		{
			name: "one",
			build: func(t *testing.T) (Options, choice) {
				t.Helper()

				return phpBox(t), choiceOne
			},
			before: []string{"up"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			opts, choose := tc.build(t)
			s := startSession(t, opts, choose, 80, 24)

			s.send(tc.before...)
			s.program.Send(press("enter"))
			play(s.want, "enter")
			s.finish()

			drawing := s.drawing()
			s.waitFor(trimmed(slices.Concat(s.printed, drawing)))
			s.cursorAt(len(s.printed) + len(drawing) - 1)
		})
	}
}

func TestProgram_TheBoxGoesAwayAndTheCursorReturnsToItsFirstLine(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"esc", "v", "ctrl+c"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			s := startSession(t, extensionsBox(t), choiceSeveral, 80, 24)

			s.send("down", "space")
			s.program.Send(press(key))
			s.finish()

			s.waitFor(s.printed)
			s.cursorAt(len(s.printed))
		})
	}
}

func TestProgram_FollowsTheHeightOfTheTerminal(t *testing.T) {
	t.Parallel()

	opts := phpBox(t)
	opts.Rows = manyRows(30)
	opts.Start = 0

	s := startSession(t, opts, choiceOne, 80, 24)

	s.send(repeat("down", 14)...)
	s.resize(80, 14)
	s.resize(80, 30)
	s.send(repeat("up", 5)...)
	s.resize(80, 9)
	s.send("enter")
	s.finish()
}

func TestProgram_FitsANarrowTerminal(t *testing.T) {
	t.Parallel()

	s := startSession(t, extensionsBox(t), choiceSeveral, 40, 24)

	s.send("down", "space", "a")
	s.send("enter")
	s.finish()
}

func TestProgram_FollowsTheWidthOfTheTerminal(t *testing.T) {
	t.Parallel()

	s := startSession(t, extensionsBox(t), choiceSeveral, 80, 24)

	s.send("down")
	s.resize(40, 24)
	s.send("space")
	s.resize(20, 24)
	s.resize(140, 24)
	s.send("enter")
	s.finish()
}
