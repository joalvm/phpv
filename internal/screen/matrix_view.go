package screen

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/picker"
	"github.com/joalvm/phpv/internal/screen/matrix"
)

const (
	// noteRoom is how many rows the body of Extensions and Settings needs for
	// the box below its rows: with fewer, the box goes first and the rows keep
	// what there is. It is what the approved screen of Settings takes at 17 rows
	// of terminal: its head and five rows, the empty row and the box.
	noteRoom = 10

	// noteRows are the rows that the box takes from the matrix besides its text:
	// an empty one and its two borders.
	noteRows = 3
)

// matrixRoom returns how many of the room rows of the body the matrix has for
// its grid: what is left once the box takes its rows, or, in a body too low for
// the box, what is left once the line that says how many changes wait takes its
// row.
func (m Model) matrixRoom(room int) int {
	switch {
	case room >= noteRoom:
		return room - noteRows - len(m.noteLines(m.matrix.Note(picker.Inside(m.frameWidth())), room))
	case m.matrix.Pending() > 0:
		return room - 1
	}

	return room
}

// matrixBody returns the lines of Extensions and Settings: the matrix, and under
// it the box about the row of the cursor, with the changes that wait for ctrl+s
// in its last line. A body too low for the box shows that count in a line of its
// own, under the rows.
func (m Model) matrixBody() []string {
	if err := m.matrix.Err(); err != nil {
		return m.problemLines(err)
	}

	lines := m.matrix.Body()
	count := m.matrix.PendingText()

	if room := m.layout().room; room >= noteRoom {
		width := m.frameWidth()
		note := m.matrix.Note(picker.Inside(width))

		return append(append(lines, ""), picker.Frame(m.opts.Color, width, note.Title, m.noteLines(note, room), count)...)
	}

	if count != "" {
		lines = append(lines, indentation+m.paint(console.ToneFaint, count))
	}

	return lines
}

// noteLines returns the text of the box about note: one line, or as many as it
// needs in a terminal where one is not enough, while the rows above keep the room
// that the smallest body with a box gives them. The last line has what is left.
func (m Model) noteLines(note matrix.Note, room int) []string {
	lines := strings.Split(ansi.Wrap(note.Line, max(picker.Inside(m.frameWidth()), 1), " "), "\n")
	most := room - noteRoom + 1

	if len(lines) > most {
		lines = append(lines[:most-1:most-1], strings.Join(lines[most-1:], " "))
	}

	return lines
}
