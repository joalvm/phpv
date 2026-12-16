package consoletest

import (
	"strconv"
	"strings"
)

// cell is one column of a terminal: the character that shows and the letter
// of its tone.
type cell struct {
	char rune
	tone rune
}

// terminal is the screen of a terminal in memory: it draws what a command
// writes as a terminal does, so a test reads what the user sees and not the
// bytes that drew it.
type terminal struct {
	rows     [][]cell
	row, col int
	pen      pen
}

// pen is how the next character shows: the codes of its colors, and whether
// it is bold or dim.
type pen struct {
	bold, dim        bool
	color, backcolor string
}

// newTerminal returns a terminal that shows output.
func newTerminal(output string) *terminal {
	t := &terminal{rows: make([][]cell, 1)}

	for rest := output; rest != ""; {
		before, after, found := strings.Cut(rest, "\x1b[")
		t.write(before)

		if !found {
			break
		}

		end := strings.IndexFunc(after, func(r rune) bool { return r >= '@' && r <= '~' })
		if end < 0 {
			break
		}

		t.control(after[end], after[:end])
		rest = after[end+1:]
	}

	return t
}

// write shows text at the cursor, over what was there.
func (t *terminal) write(text string) {
	for _, r := range text {
		switch r {
		case '\r':
			t.col = 0
		case '\n':
			t.row, t.col = t.row+1, 0
			if t.row == len(t.rows) {
				t.rows = append(t.rows, nil)
			}
		default:
			for len(t.rows[t.row]) <= t.col {
				t.rows[t.row] = append(t.rows[t.row], cell{char: ' ', tone: ' '})
			}

			t.rows[t.row][t.col] = cell{char: r, tone: t.pen.tone()}
			t.col++
		}
	}
}

// control does what the sequence that ends in final asks: to change the pen,
// to go up, or to erase from the cursor on. No other one reaches the terminal
// from a command of phpv.
func (t *terminal) control(final byte, args string) {
	switch final {
	case 'm':
		t.pen.change(strings.Split(args, ";"))
	case 'A':
		up, err := strconv.Atoi(args)
		if err != nil {
			up = 1
		}

		t.row = max(0, t.row-up)
	case 'J':
		t.rows = t.rows[:t.row+1]
		t.rows[t.row] = t.rows[t.row][:min(t.col, len(t.rows[t.row]))]
	}
}

// change sets the pen as the codes of a color sequence say.
func (p *pen) change(codes []string) {
	for len(codes) > 0 {
		// A color of the palette of 256 takes three codes: 38;5;16.
		taken := 1
		if (codes[0] == "38" || codes[0] == "48") && len(codes) >= 3 {
			taken = 3
		}

		p.set(strings.Join(codes[:taken], ";"))

		codes = codes[taken:]
	}
}

// set changes the pen as one code says.
func (p *pen) set(code string) {
	switch {
	case code == "" || code == "0":
		*p = pen{}
	case code == "1":
		p.bold = true
	case code == "2":
		p.dim = true
	case strings.HasPrefix(code, "4"):
		p.backcolor = code
	default:
		p.color = code
	}
}

// tone returns the letter that a screen of docs/specs/screens gives to what
// the pen writes, or ? for a color that no tone has.
func (p *pen) tone() rune {
	if p.backcolor != "" {
		return letterOf(map[string]rune{"48;5;24": 't', "44": 'i', "42": 'd', "43": 'w', "41": 'e'}, p.backcolor)
	}

	if p.dim {
		return '.'
	}

	if p.color == "" {
		if p.bold {
			return 'S'
		}

		return ' '
	}

	letter := letterOf(map[string]rune{"32": 'g', "91": 'r', "33": 'y', "36": 'c', "90": 'f'}, p.color)
	if p.bold {
		return letter - 'a' + 'A'
	}

	return letter
}

// letterOf returns the letter of code, or ? when it has none.
func letterOf(letters map[string]rune, code string) rune {
	if letter, ok := letters[code]; ok {
		return letter
	}

	return '?'
}
