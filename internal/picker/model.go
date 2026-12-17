package picker

import (
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
)

// choice is what the user does in a box: take one row, or mark several.
type choice int

const (
	choiceOne choice = iota
	choiceSeveral
)

// outcome is how a box ended, or that it did not end yet.
type outcome int

const (
	running outcome = iota
	finished
	left
	key
	interrupted
)

// maxRows is the most rows that a box shows at once.
const maxRows = 12

// interruptMsg tells the box that its context or its input ended.
type interruptMsg struct{}

// model is the state of a box: where the cursor is, which rows are marked
// and how much of the terminal the box has.
type model struct {
	opts   Options
	choice choice

	cursor int

	// first is the first row that the box shows.
	first int

	// marked says, row by row, whether the user marked it. Only a free row
	// of a box that takes several is ever marked.
	marked []bool

	// width and height are the size of the terminal, or 0 before it says.
	width  int
	height int

	// limit is how many rows a screen gave the box, which then shows as many
	// as that and no more, or 0 when the box sizes itself by the terminal.
	limit int

	// standing is the cell that shows in the last place of a row in place of
	// the ones that the row has, for a row that a screen is working on.
	standing map[int]console.Cell

	outcome outcome

	// trail is what the box is drawn on.
	trail *trail
}

// newModel returns the model of a box that opens with the cursor on the row
// that opts names, and with the rows marked that opts says.
func newModel(opts Options, kind choice) *model {
	m := &model{opts: opts, choice: kind, marked: make([]bool, len(opts.Rows)), trail: &trail{out: opts.Stdout}}

	for i, row := range opts.Rows {
		m.marked[i] = kind == choiceSeveral && row.Mark == MarkFree && row.Marked
	}

	m.cursor = max(0, min(opts.Start, len(opts.Rows)-1))
	m.scroll()

	return m
}

// Init implements tea.Model.
func (m *model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.scroll()
	case tea.KeyPressMsg:
		if m.outcome == running {
			m.press(msg.String())
			// A mark changes the text of the keys, and with it how many lines
			// they leave to the rows.
			m.scroll()
		}
	case interruptMsg:
		if m.outcome == running {
			m.outcome = interrupted
		}
	}

	if m.outcome == running {
		return m, nil
	}

	return m, tea.Quit
}

// press does what the key named name asks. A key that means nothing to the
// box changes nothing.
func (m *model) press(name string) {
	switch name {
	case "up":
		m.move(-1)
	case "down":
		m.move(1)
	case "space":
		m.mark()
	case "a":
		m.markAll()
	case "enter":
		m.enter()
	case "esc":
		m.outcome = left
	case "ctrl+c":
		m.outcome = interrupted
	default:
		m.extra(name)
	}
}

// extra ends the box with the answer Key when name is the extra key.
func (m *model) extra(name string) {
	if m.opts.ExtraKey != "" && name == m.opts.ExtraKey {
		m.outcome = key
	}
}

// move takes the cursor one row up or down, and stops at the first and the
// last row.
func (m *model) move(step int) {
	m.cursor = max(0, min(m.cursor+step, len(m.opts.Rows)-1))
}

// mark flips the row of the cursor, when the box takes several and the row
// is free.
func (m *model) mark() {
	if m.choice == choiceSeveral && m.opts.Rows[m.cursor].Mark == MarkFree {
		m.marked[m.cursor] = !m.marked[m.cursor]
	}
}

// markAll marks every free row, or unmarks them all when every one is
// marked already.
func (m *model) markAll() {
	if m.choice != choiceSeveral {
		return
	}

	every := true

	for i, row := range m.opts.Rows {
		if row.Mark == MarkFree && !m.marked[i] {
			every = false
		}
	}

	for i, row := range m.opts.Rows {
		if row.Mark == MarkFree {
			m.marked[i] = !every
		}
	}
}

// enter takes the row of the cursor, or the marked rows. With none marked
// there is nothing to take, and the box ends as it does with esc.
func (m *model) enter() {
	if m.choice == choiceSeveral && m.count() == 0 {
		m.outcome = left

		return
	}

	m.outcome = finished
}

// count returns how many rows are marked.
func (m *model) count() int {
	return len(m.markedRows())
}

// markedRows returns the marked rows, in order.
func (m *model) markedRows() []int {
	var rows []int

	for i, marked := range m.marked {
		if marked {
			rows = append(rows, i)
		}
	}

	return rows
}

// state returns what the texts that follow the box ask for.
func (m *model) state() State {
	return State{Cursor: m.cursor, Marked: m.count()}
}

// visible returns how many rows the box shows: all it has, up to 12, and
// fewer when the terminal is too short for them, the lines around them and
// one line of what is above the box, which never takes the whole terminal. A
// screen that gave the box its rows decides instead, with no limit of 12. It
// shows one row at least.
func (m *model) visible() int {
	fits := maxRows

	switch {
	case m.limit > 0:
		fits = m.limit
	case m.height > 0:
		fits = min(maxRows, m.height-m.around()-1)
	}

	return max(1, min(len(m.opts.Rows), fits))
}

// scroll moves the first row in sight so that the box shows as many rows as
// it can and the cursor is one of them.
func (m *model) scroll() {
	rows := m.visible()

	m.first = max(0, min(m.first, len(m.opts.Rows)-rows))
	m.first = max(m.cursor-rows+1, min(m.first, m.cursor))
}

// result returns what the user did, once the box ended.
func (m *model) result() Result {
	answer := Result{Cursor: m.cursor}

	switch m.outcome {
	case finished:
		answer.Answer = Chosen
		answer.Rows = m.chosen()
	case left:
		answer.Answer = Left
	case key:
		answer.Answer = Key
		answer.Rows = m.markedRows()
	case running, interrupted:
	}

	return answer
}

// chosen returns the rows that Enter took: the row of the cursor when the
// box takes one, and the marked rows when it takes several.
func (m *model) chosen() []int {
	if m.choice == choiceOne {
		return []int{m.cursor}
	}

	return m.markedRows()
}
