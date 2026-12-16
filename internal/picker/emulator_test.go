package picker

import (
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

// emulator is the smallest terminal that can tell where a program leaves
// its text and its cursor: it follows what a line drawing program writes,
// which is text, a return, a line feed, moves of the cursor and erasures.
// It has as many rows as the program reaches, so nothing scrolls, and it
// keeps the sequences that it does not follow, so a test can say that none
// of them moves the cursor.
type emulator struct {
	width int

	// returns makes a line feed start at the first column, as a terminal that
	// is not in raw mode does.
	returns bool

	rows    [][]rune
	row     int
	col     int
	hidden  bool
	unknown []string
	pending string
}

// newEmulator returns an empty terminal of width columns, with its cursor
// on the first one of the first row.
func newEmulator(width int) *emulator {
	return &emulator{width: width, rows: [][]rune{nil}}
}

// newBoxEmulator returns an emulator for the box of a test, whose keys come from
// no terminal. Bubble Tea then writes for a terminal that is not in raw mode,
// except on Windows.
func newBoxEmulator(width int) *emulator {
	e := newEmulator(width)
	e.returns = runtime.GOOS != "windows"

	return e
}

// write takes what a program wrote. A sequence that the end of data cut in
// two is finished by the next write.
func (e *emulator) write(data []byte) {
	text := e.pending + string(data)
	e.pending = ""

	runes := []rune(text)

	for i := 0; i < len(runes); i++ {
		switch r := runes[i]; r {
		case '\x1b':
			used, complete := e.sequence(runes[i:])
			if !complete {
				e.pending = string(runes[i:])

				return
			}

			i += used - 1
		case '\r':
			e.col = 0
		case '\n':
			e.moveTo(e.row+1, e.col)

			if e.returns {
				e.col = 0
			}
		default:
			e.put(r)
		}
	}
}

// sequence follows the escape sequence at the start of runes, and returns
// how many characters it took, and false when runes ends before it does.
func (e *emulator) sequence(runes []rune) (int, bool) {
	if len(runes) < 2 {
		return 0, false
	}

	switch runes[1] {
	case '[':
		return e.control(runes)
	case ']':
		for i := 2; i < len(runes); i++ {
			if runes[i] == '\a' {
				return i + 1, true
			}

			if runes[i] == '\x1b' && i+1 < len(runes) && runes[i+1] == '\\' {
				return i + 2, true
			}
		}

		return 0, false
	}

	e.unknown = append(e.unknown, string(runes[:2]))

	return 2, true
}

// control follows the sequence of runes that starts with ESC and [.
func (e *emulator) control(runes []rune) (int, bool) {
	end := 2
	for end < len(runes) && runes[end] >= 0x20 && runes[end] <= 0x3f {
		end++
	}

	if end == len(runes) {
		return 0, false
	}

	parameters, final := string(runes[2:end]), runes[end]

	if strings.ContainsAny(parameters, "?<>=") {
		e.mode(parameters, final)
	} else {
		e.command(numbers(parameters), final, string(runes[:end+1]))
	}

	return end + 1, true
}

// mode follows a private mode, of which only the cursor matters.
func (e *emulator) mode(parameters string, final rune) {
	switch {
	case parameters == "?25" && final == 'l':
		e.hidden = true
	case parameters == "?25" && final == 'h':
		e.hidden = false
	case strings.ContainsRune("hlumcp", final):
	default:
		e.unknown = append(e.unknown, "\x1b["+parameters+string(final))
	}
}

// command follows a sequence of numbers and a final letter.
func (e *emulator) command(n []int, final rune, whole string) {
	switch final {
	case 'A', 'B', 'C', 'D', 'G':
		e.move(final, first(n, 1))
	case 'H':
		e.home(n)
	case 'J':
		e.eraseScreen(first(n, 0))
	case 'K':
		e.eraseLine(first(n, 0))
	case 'X':
		e.eraseCharacters(first(n, 1))
	case 'm', 'h', 'l', 'u':
	default:
		e.unknown = append(e.unknown, whole)
	}
}

// first returns the first of the numbers of a sequence, or fallback when
// it has none or the number is 0.
func first(n []int, fallback int) int {
	if len(n) == 0 || n[0] == 0 {
		return fallback
	}

	return n[0]
}

// move follows the sequences that move the cursor: up, down, right, left,
// and to a column counted from 1.
func (e *emulator) move(final rune, by int) {
	switch final {
	case 'A':
		e.moveTo(max(0, e.row-by), e.col)
	case 'B':
		e.moveTo(e.row+by, e.col)
	case 'C':
		e.col = min(e.width-1, e.col+by)
	case 'D':
		e.col = max(0, e.col-by)
	case 'G':
		e.col = min(e.width-1, by-1)
	}
}

// home puts the cursor at the row and the column that n says, counted from
// 1, which is the first of the screen when n is empty.
func (e *emulator) home(n []int) {
	row, col := 1, 1

	if len(n) > 0 && n[0] > 0 {
		row = n[0]
	}

	if len(n) > 1 && n[1] > 0 {
		col = n[1]
	}

	e.moveTo(row-1, min(e.width-1, col-1))
}

// numbers returns the numbers of the parameters of a sequence.
func numbers(parameters string) []int {
	var found []int

	for part := range strings.SplitSeq(parameters, ";") {
		value, _ := strconv.Atoi(part)
		found = append(found, value)
	}

	return found
}

// moveTo puts the cursor on a row, adding the rows it lacks.
func (e *emulator) moveTo(row, col int) {
	for len(e.rows) <= row {
		e.rows = append(e.rows, nil)
	}

	e.row, e.col = row, col
}

// put writes one character at the cursor. A character that comes after the
// last column goes to the next row, as in a terminal that wraps.
func (e *emulator) put(r rune) {
	if e.col >= e.width {
		e.moveTo(e.row+1, 0)
	}

	line := e.rows[e.row]
	for len(line) <= e.col {
		line = append(line, ' ')
	}

	line[e.col] = r
	e.rows[e.row] = line
	e.col++
}

// eraseScreen follows ESC [ n J: 0 erases from the cursor to the end, 2
// erases all.
func (e *emulator) eraseScreen(mode int) {
	switch mode {
	case 0:
		e.eraseLine(0)

		for i := e.row + 1; i < len(e.rows); i++ {
			e.rows[i] = nil
		}
	case 2:
		for i := range e.rows {
			e.rows[i] = nil
		}
	}
}

// eraseLine follows ESC [ n K: 0 erases from the cursor to the end of the
// row, 2 erases the row.
func (e *emulator) eraseLine(mode int) {
	line := e.rows[e.row]

	switch mode {
	case 0:
		if e.col < len(line) {
			e.rows[e.row] = line[:e.col]
		}
	case 2:
		e.rows[e.row] = nil
	}
}

// eraseCharacters follows ESC [ n X: it blanks n characters from the
// cursor, and leaves the cursor where it is.
func (e *emulator) eraseCharacters(n int) {
	line := e.rows[e.row]

	for i := e.col; i < min(e.col+n, len(line)); i++ {
		line[i] = ' '
	}
}

// screen returns the rows without the spaces at their ends and without the
// empty rows at the end of the screen.
func (e *emulator) screen() []string {
	lines := make([]string, len(e.rows))
	for i, row := range e.rows {
		lines[i] = strings.TrimRight(string(row), " ")
	}

	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	return lines
}

// trimmed returns lines as screen returns the rows: without the spaces at
// their ends and without the empty lines at the end.
func trimmed(lines []string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = strings.TrimRight(line, " ")
	}

	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}

	return out
}

func TestEmulator_FollowsTextMovesAndErasures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		input  string
		want   []string
		row    int
		col    int
		hidden bool
	}{
		{name: "text", input: "ab\r\ncd", want: []string{"ab", "cd"}, row: 1, col: 2},
		{name: "a line feed keeps the column", input: "ab\ncd", want: []string{"ab", "  cd"}, row: 1, col: 4},
		{name: "up and over", input: "ab\r\ncd\x1b[1AX", want: []string{"abX", "cd"}, row: 0, col: 3},
		{name: "up stops at the first row", input: "ab\x1b[5AX", want: []string{"abX"}, row: 0, col: 3},
		{name: "down adds rows", input: "ab\x1b[2Bz", want: []string{"ab", "", "  z"}, row: 2, col: 3},
		{name: "column", input: "abcd\x1b[2GX", want: []string{"aXcd"}, row: 0, col: 2},
		{name: "forward and back", input: "abcd\x1b[3D\x1b[1CX", want: []string{"abXd"}, row: 0, col: 3},
		{name: "position", input: "ab\r\ncd\x1b[1;2HX", want: []string{"aX", "cd"}, row: 0, col: 2},
		{name: "erase to the end of the line", input: "abcd\r\x1b[2C\x1b[K", want: []string{"ab"}, row: 0, col: 2},
		{name: "erase the line", input: "ab\r\ncd\x1b[2K", want: []string{"ab"}, row: 1, col: 2},
		{name: "erase to the end of the screen", input: "ab\r\ncd\r\nef\x1b[2A\r\x1b[J", want: nil, row: 0, col: 0},
		{name: "erase from the middle", input: "abc\r\ndef\x1b[1A\x1b[1G\x1b[1C\x1b[J", want: []string{"a"}, row: 0, col: 1},
		{name: "erase characters", input: "abcd\r\x1b[2X", want: []string{"  cd"}, row: 0, col: 0},
		{name: "colors say nothing", input: "\x1b[1;36mab\x1b[0m", want: []string{"ab"}, row: 0, col: 2},
		{name: "the cursor hides", input: "\x1b[?25lab", want: []string{"ab"}, row: 0, col: 2, hidden: true},
		{name: "the cursor shows again", input: "\x1b[?25l\x1b[?25hab", want: []string{"ab"}, row: 0, col: 2},
		{name: "titles say nothing", input: "\x1b]0;a title\aab\x1b]0;other\x1b\\", want: []string{"ab"}, row: 0, col: 2},
		{name: "a text that fills the row wraps at the next character", input: "abcd" + "ef", want: []string{"abcd", "ef"}, row: 1, col: 2},
		{name: "a row that is full takes the return without wrapping", input: "abcd\r\nef", want: []string{"abcd", "ef"}, row: 1, col: 2},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			term := newEmulator(4)
			term.write([]byte(tc.input))

			if diff := cmp.Diff(tc.want, term.screen(), cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("screen after %q (-want +got):\n%s", tc.input, diff)
			}

			if term.row != tc.row || term.col != tc.col || term.hidden != tc.hidden {
				t.Errorf("cursor after %q is at %d,%d hidden %v, want %d,%d hidden %v",
					tc.input, term.row, term.col, term.hidden, tc.row, tc.col, tc.hidden)
			}

			if len(term.unknown) != 0 {
				t.Errorf("sequences that %q has and the emulator does not follow: %q", tc.input, term.unknown)
			}
		})
	}
}

func TestEmulator_JoinsASequenceThatTheEndOfDataCut(t *testing.T) {
	t.Parallel()

	term := newEmulator(10)
	term.write([]byte("ab\r\ncd\x1b["))
	term.write([]byte("1AX"))

	if diff := cmp.Diff([]string{"abX", "cd"}, term.screen()); diff != "" {
		t.Errorf("screen with a sequence in two writes (-want +got):\n%s", diff)
	}
}

func TestEmulator_KeepsTheSequencesItDoesNotFollow(t *testing.T) {
	t.Parallel()

	term := newEmulator(10)
	term.write([]byte("a\x1b[3Tb\x1b7\x1b[?9999z"))

	want := []string{"\x1b[3T", "\x1b7", "\x1b[?9999z"}
	if diff := cmp.Diff(want, term.unknown); diff != "" {
		t.Errorf("unknown sequences (-want +got):\n%s", diff)
	}
}

func TestTrimmed_DropsTheSpacesAtTheEndsAndTheEmptyLinesAtTheEnd(t *testing.T) {
	t.Parallel()

	got := trimmed([]string{"a  ", "", "  b ", "", "  "})
	if want := []string{"a", "", "  b"}; !slices.Equal(got, want) {
		t.Errorf("trimmed(...) = %q, want %q", got, want)
	}
}
