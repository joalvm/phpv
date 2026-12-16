package picker

import (
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
)

const (
	// maxWidth is how wide a box is, and the width of the lines of a block.
	maxWidth = 79

	// minWidth is the width below which a box does not get narrower: it
	// keeps room for one character of a cell.
	minWidth = 12

	// beside is how many columns the frame takes on each side of the cells
	// of a row: " │ › ● " before them and " │" after.
	beside = 9

	// linesBelow is how many lines follow the frame: the detail of the row
	// of the cursor, an empty one, and the keys.
	linesBelow = 3
)

// View implements tea.Model.
func (m *model) View() tea.View {
	return tea.NewView(m.render())
}

// render returns what the box shows: the frame and the lines below it while
// it runs, the faint frame of what was chosen when it ended with an answer,
// and nothing when the user left it, so the box goes away.
func (m *model) render() string {
	switch m.outcome {
	case running:
		return strings.Join(m.running(), "\n")
	case finished:
		return strings.Join(m.faint(), "\n") + "\n"
	case left, key, interrupted:
	}

	return ""
}

// running returns the lines of a box that waits for a key.
func (m *model) running() []string {
	ink := painter{color: m.opts.Color}
	grid := m.layout()
	lines := []string{m.topLine(ink)}

	if len(m.opts.Header) > 0 {
		lines = append(lines, m.headerLine(ink, grid))
	}

	for i := m.first; i < m.first+m.visible(); i++ {
		lines = append(lines, m.rowLine(ink, grid, i))
	}

	return append(lines, m.bottomLine(ink),
		ink.faint(m.indented(m.opts.Rows[m.cursor].Detail)), "", ink.faint(m.indented(m.keys())))
}

// faint returns the lines of a box that ended with a choice: the frame and
// the chosen rows, with no color but the faint one.
func (m *model) faint() []string {
	plain := painter{}
	grid := m.layout()
	lines := []string{m.topLine(plain)}

	if len(m.opts.Header) > 0 {
		lines = append(lines, m.headerLine(plain, grid))
	}

	for _, i := range m.chosen() {
		lines = append(lines, m.chosenLine(grid, i))
	}

	lines = append(lines, m.bottomLine(plain))

	for i, line := range lines {
		lines[i] = painter{color: m.opts.Color}.faint(line)
	}

	return lines
}

// around returns how many lines the box takes besides its rows.
func (m *model) around() int {
	lines := 2 + linesBelow
	if len(m.opts.Header) > 0 {
		lines++
	}

	return lines
}

// frameWidth returns how wide the lines of the box are: 79 columns, or the
// width of the terminal when that is narrower.
func (m *model) frameWidth() int {
	if m.width <= 0 {
		return maxWidth
	}

	return min(max(m.width, minWidth), maxWidth)
}

// layout returns where the columns of the box go.
func (m *model) layout() layout {
	return newLayout(m.opts.Header, m.opts.Rows, m.opts.Widths, m.frameWidth()-beside)
}

// topLine returns the line that holds the question.
func (m *model) topLine(ink painter) string {
	width := m.frameWidth()
	if m.opts.Question == "" {
		return " " + ink.accent("┌"+strings.Repeat("─", width-3)+"┐")
	}

	question := fit(m.opts.Question, width-6)
	dashes := strings.Repeat("─", width-5-utf8.RuneCountInString(question))

	return " " + ink.accent("┌") + " " + question + " " + ink.accent(dashes+"┐")
}

// bottomLine returns the line that holds the text of the state.
func (m *model) bottomLine(ink painter) string {
	width := m.frameWidth()

	var text string
	if m.opts.Bottom != nil {
		text = fit(m.opts.Bottom(m.state()), width-8)
	}

	if text == "" {
		return " " + ink.accent("└"+strings.Repeat("─", width-3)+"┘")
	}

	dashes := strings.Repeat("─", width-7-utf8.RuneCountInString(text))

	return " " + ink.accent("└"+dashes) + " " + text + " " + ink.accent("──┘")
}

// headerLine returns the row of titles.
func (m *model) headerLine(ink painter, grid layout) string {
	return frame(ink, grid, "   ", m.opts.Header, ink.cell)
}

// rowLine returns row i, with the cursor and the mark in front of its cells.
func (m *model) rowLine(ink painter, grid layout, i int) string {
	cursor, paint := " ", ink.cell
	if i == m.cursor {
		cursor, paint = ink.accent("›"), ink.strong
	}

	return frame(ink, grid, cursor+" "+m.glyph(ink, i), m.opts.Rows[i].Cells, paint)
}

// chosenLine returns row i as the last drawing shows it: marked, with no
// cursor.
func (m *model) chosenLine(grid layout, i int) string {
	plain := painter{}

	return frame(plain, grid, "  "+m.chosenMark(), m.opts.Rows[i].Cells, plain.cell)
}

// frame returns a line between the vertical lines of the box: what goes
// before the cells, which is the cursor and the mark, and the cells in grid.
func frame(ink painter, grid layout, lead string, cells []console.Cell, paint func(console.Cell) string) string {
	return " " + ink.accent("│") + " " + lead + " " + grid.line(cells, paint) + " " + ink.accent("│")
}

// glyph returns the mark of row i.
func (m *model) glyph(ink painter, i int) string {
	switch m.opts.Rows[i].Mark {
	case MarkThere:
		return ink.tone(console.ToneGood, "●")
	case MarkWarning:
		return ink.tone(console.ToneWarning, "!")
	case MarkFree:
	}

	switch {
	case m.choice == choiceOne:
		return "○"
	case m.marked[i]:
		return "■"
	}

	return "□"
}

// chosenMark returns the mark of a row in the last drawing.
func (m *model) chosenMark() string {
	if m.choice == choiceOne {
		return "●"
	}

	return "■"
}

// indented returns text two columns from the left and cut to the box, or
// nothing for an empty text.
func (m *model) indented(text string) string {
	if text == "" {
		return ""
	}

	return "  " + fit(text, m.frameWidth()-2)
}

// keys returns the line that names the keys that work in this box.
func (m *model) keys() string {
	state := m.state()
	words := m.opts.Translator

	hints := []string{words.Text("picker.hint_move")}
	if m.choice == choiceSeveral {
		hints = append(hints, words.Text("picker.hint_mark"), words.Text("picker.hint_all"))
	}

	if m.opts.Enter != nil {
		hints = append(hints, m.opts.Enter(state))
	}

	if m.opts.ExtraKey != "" {
		hints = append(hints, m.opts.ExtraHint)
	}

	return strings.Join(append(hints, words.Text("picker.hint_leave")), "  ")
}

// painter paints the parts of a box when color is on, and leaves the text as
// it is when it is off.
type painter struct {
	color bool
}

// tone paints text in the tone of console.
func (i painter) tone(tone console.Tone, text string) string {
	if !i.color {
		return text
	}

	return console.Paint(tone, text)
}

// accent paints the lines of the box and its cursor.
func (i painter) accent(text string) string {
	if !i.color {
		return text
	}

	return console.PaintAccent(text)
}

// faint paints what is of no use to the choice, like the keys.
func (i painter) faint(text string) string {
	return i.tone(console.ToneFaint, text)
}

// strong paints a cell of the row of the cursor: a plain one in bold, and
// any other in its own tone.
func (i painter) strong(cell console.Cell) string {
	if cell.Tone == console.TonePlain {
		return i.tone(console.ToneStrong, cell.Text)
	}

	return i.cell(cell)
}

// cell paints a cell in its own tone.
func (i painter) cell(cell console.Cell) string {
	return i.tone(cell.Tone, cell.Text)
}
