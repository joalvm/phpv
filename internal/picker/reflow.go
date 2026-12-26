package picker

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"

	"github.com/joalvm/phpv/internal/console"
)

// trail is what a box is drawn on: the writer of the command, and where the
// cursor is, in rows and columns from the first character of the box. A
// terminal that gets narrower breaks the lines that no longer fit, which moves
// the cursor down, and Bubble Tea, which draws again from where it left the
// cursor, would leave the top of the old box above the new one.
type trail struct {
	mu       sync.Mutex
	out      io.Writer
	row, col int

	// next is what the box shows from the next time that Bubble Tea draws, which
	// it does some times a second, and drawn is what the terminal has.
	next, drawn []string
}

// fileTrail is the trail of a file, which Bubble Tea asks for the size of its
// terminal.
type fileTrail struct {
	*os.File

	trail *trail
}

// Write writes data on the file of the trail.
func (f fileTrail) Write(data []byte) (int, error) { return f.trail.Write(data) }

// writer returns what Bubble Tea writes on.
func (t *trail) writer() io.Writer {
	if file, ok := t.out.(*os.File); ok {
		return fileTrail{File: file, trail: t}
	}

	return t
}

// draws says what the box shows from now on.
func (t *trail) draws(lines []string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.next = lines
}

// Write writes data, which draws what the box shows, and follows the cursor
// through it.
func (t *trail) Write(data []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.drawn = t.next

	parser := ansi.GetParser()
	defer ansi.PutParser(parser)

	for rest := data; len(rest) > 0; {
		sequence, width, size, _ := ansi.DecodeSequence(rest, ansi.NormalState, parser)

		if ansi.HasCsiPrefix(sequence) {
			t.move(parser)
		} else {
			t.follow(string(sequence), width)
		}

		rest = rest[size:]
	}

	n, err := t.out.Write(data)
	if err != nil {
		return n, fmt.Errorf("draw the box: %w", err)
	}

	return n, nil
}

// follow moves the cursor as text does, which is a character of width columns,
// a return, or a line feed.
func (t *trail) follow(text string, width int) {
	switch text {
	case "\r":
		t.col = 0
	case "\n":
		t.row++
	default:
		t.col += width
	}
}

// move moves the cursor as the control sequence that parser read. The ones that
// move nothing, like a color, are left.
func (t *trail) move(parser *ansi.Parser) {
	count, _ := parser.Param(0, 1)

	switch parser.Command() {
	case 'A':
		t.row -= count
	case 'B':
		t.row += count
	case 'C':
		t.col += count
	case 'D':
		t.col -= count
	case 'G':
		t.col = count - 1
	}
}

// clear erases the box when it has a line that a terminal of columns breaks,
// and leaves the cursor as far below its first row as Bubble Tea believes. An
// empty row never breaks, so nothing is left to erase until the next drawing,
// however many times the terminal changes before it.
func (t *trail) clear(columns int) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if !slices.ContainsFunc(t.drawn, func(line string) bool { return console.Width(line) > columns }) {
		return
	}

	broken := 0
	for i, line := range t.drawn {
		if i < t.row {
			broken += max(console.Width(line)-1, 0) / columns
		}
	}

	broken += t.col / columns

	_, _ = io.WriteString(t.out, "\r"+ansi.CursorUp(broken+t.row)+ansi.EraseScreenBelow+strings.Repeat("\n", t.row))
	t.drawn, t.col = nil, 0
}

// size returns the size of the terminal now, or said when the box is drawn on
// no terminal. A window whose border is dragged is often narrower already than
// the last size that it said.
func (t *trail) size(said tea.WindowSizeMsg) tea.WindowSizeMsg {
	file, ok := t.out.(*os.File)
	if !ok {
		return said
	}

	width, height, err := term.GetSize(file.Fd())
	if err != nil || width <= 0 || height <= 0 {
		return said
	}

	return tea.WindowSizeMsg{Width: width, Height: height}
}

// reflow is a filter of the messages of the box: it erases the one that a
// narrower terminal broke, before Bubble Tea draws it in its new size.
func (m *model) reflow(_ tea.Model, msg tea.Msg) tea.Msg {
	said, ok := msg.(tea.WindowSizeMsg)
	if !ok {
		return msg
	}

	size := m.trail.size(said)
	if size.Width > 0 {
		m.trail.clear(size.Width)
	}

	return size
}
