package picker

import (
	"cmp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
)

const (
	// maxWidth is how wide a box is, and the width of the lines of a block.
	maxWidth = 79

	// minWidth is the width below which a box does not get narrower: it
	// keeps room for one character of a cell.
	minWidth = 12

	// edges is how many columns the lines of the frame take in a row, with
	// the spaces beside them: " │ " before the text and " │" after it.
	edges = 5

	// beside is how many columns a row gives to what is not its cells: the
	// edges, and the cursor and the mark, "› ● ".
	beside = edges + 4

	// linesBelow is how many lines follow the frame before the ones of the
	// keys: the detail of the row of the cursor, and an empty one.
	linesBelow = 2
)

// View implements tea.Model.
func (m *model) View() tea.View {
	return tea.NewView(m.render())
}

// render returns what the box shows: the frame and the lines below it while
// it runs, the frame of what was chosen when it ended with an answer,
// and nothing when the user left it, so the box goes away.
func (m *model) render() string {
	switch m.outcome {
	case running:
		return strings.Join(m.running(), "\n")
	case finished:
		return strings.Join(m.answered(), "\n") + "\n"
	case left, key, interrupted:
	}

	return ""
}

// running returns the lines of a box that waits for a key.
func (m *model) running() []string {
	ink := painter{color: m.opts.Color, lines: console.ToneAccent}
	grid := m.layout()
	lines := []string{m.topLine(ink)}

	if len(m.opts.Header) > 0 {
		lines = append(lines, m.headerLine(ink, grid))
	}

	for i := m.first; i < m.first+m.visible(); i++ {
		lines = append(lines, m.rowLine(ink, grid, i))
	}

	lines = append(lines, m.bottomLine(ink), ink.faint(m.indented(m.opts.Rows[m.cursor].Detail)), "")

	for _, hints := range m.keysLines() {
		lines = append(lines, m.keysLine(ink, hints))
	}

	return lines
}

// answered returns the lines of a box that ended with a choice: the question
// and the first cell of each chosen row, between lines as dim as a rule.
func (m *model) answered() []string {
	ink := painter{color: m.opts.Color, lines: console.ToneRule}
	grid := layout{widths: []int{m.frameWidth() - edges}}
	lines := []string{m.topLine(ink)}

	for _, i := range m.chosen() {
		first := console.Cell{Text: m.opts.Rows[i].Cells[0].Text}
		lines = append(lines, frame(ink, "", grid.line([]console.Cell{first}, ink.cell)))
	}

	return append(lines, " "+ink.line("└"+strings.Repeat("─", m.frameWidth()-3)+"┘"))
}

// around returns how many lines the box takes besides its rows.
func (m *model) around() int {
	lines := 2 + linesBelow + len(m.keysLines())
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
		return " " + ink.line("┌"+strings.Repeat("─", width-3)+"┐")
	}

	question := fit(m.opts.Question, width-6)
	dashes := strings.Repeat("─", width-5-console.Width(question))

	return " " + ink.line("┌") + " " + question + " " + ink.line(dashes+"┐")
}

// bottomLine returns the line that holds the text of the state.
func (m *model) bottomLine(ink painter) string {
	width := m.frameWidth()

	var text string
	if m.opts.Bottom != nil {
		text = fit(m.opts.Bottom(m.state()), width-8)
	}

	if text == "" {
		return " " + ink.line("└"+strings.Repeat("─", width-3)+"┘")
	}

	dashes := strings.Repeat("─", width-7-console.Width(text))

	return " " + ink.line("└"+dashes) + " " + ink.faint(text) + " " + ink.line("──┘")
}

// headerLine returns the row of titles.
func (m *model) headerLine(ink painter, grid layout) string {
	return frame(ink, "    ", grid.line(m.opts.Header, ink.cell))
}

// rowLine returns row i, with the cursor and the mark in front of its cells.
func (m *model) rowLine(ink painter, grid layout, i int) string {
	cursor, cells := " ", m.cells(i)
	if i == m.cursor {
		cursor, cells = ink.accent("›"), strongFirst(cells)
	}

	return frame(ink, cursor+" "+m.glyph(ink, i)+" ", grid.line(cells, ink.cell))
}

// strongFirst returns cells with the first one in bold, when it has no tone of
// its own: the name of the row of the cursor.
func strongFirst(cells []console.Cell) []console.Cell {
	if len(cells) == 0 || cells[0].Tone != console.TonePlain {
		return cells
	}

	bold := slices.Clone(cells)
	bold[0].Tone = console.ToneStrong

	return bold
}

// cells returns the cells of row i as they show now: the row with its last
// cell changed to the one for a row that is not marked, while the user has
// not marked it.
func (m *model) cells(i int) []console.Cell {
	row := m.opts.Rows[i]
	if row.Unmarked.Text == "" || m.marked[i] || row.Mark != MarkFree || len(row.Cells) == 0 {
		return row.Cells
	}

	cells := slices.Clone(row.Cells)
	cells[len(cells)-1] = row.Unmarked

	return cells
}

// frame returns a line between the vertical lines of the box: what goes
// before the cells, which is the cursor and the mark, and the cells.
func frame(ink painter, lead, cells string) string {
	return " " + ink.line("│") + " " + lead + cells + " " + ink.line("│")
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
		return ink.faint("○")
	case m.marked[i]:
		return ink.accent("■")
	}

	return ink.faint("□")
}

// indented returns text two columns from the left and cut to the box, or
// nothing for an empty text.
func (m *model) indented(text string) string {
	if text == "" {
		return ""
	}

	return "  " + fit(text, m.frameWidth()-2)
}

// hints returns the hints of the keys that work in this box.
func (m *model) hints() []string {
	words := m.opts.Translator

	hints := []string{words.Text("picker.hint_move")}
	if m.choice == choiceSeveral {
		hints = append(hints, words.Text("picker.hint_mark"), words.Text("picker.hint_all"))
	}

	if m.opts.Enter != nil {
		hints = append(hints, m.opts.Enter(m.state()))
	}

	if m.opts.ExtraKey != "" {
		hints = append(hints, m.opts.ExtraHint)
	}

	return append(hints, cmp.Or(m.opts.Leave, words.Text("picker.hint_leave")))
}

// apart returns the space between two hints: three columns in a box that
// chooses one row, and two in one that chooses several, which has more.
func (m *model) apart() string {
	if m.choice == choiceOne {
		return "   "
	}

	return "  "
}

// keysLines returns the hints of the box, as many in each line as fit in it
// whole. A hint that is wider than the line has one of its own.
func (m *model) keysLines() [][]string {
	var lines [][]string

	used := 0

	for _, hint := range m.hints() {
		width := console.Width(hint)

		if used += len(m.apart()) + width; len(lines) == 0 || used > m.frameWidth()-2 {
			lines, used = append(lines, nil), width
		}

		lines[len(lines)-1] = append(lines[len(lines)-1], hint)
	}

	return lines
}

// keysLine returns a line of hints: each one is a key, in strong tone, and
// what it does, faint.
func (m *model) keysLine(ink painter, hints []string) string {
	painted := make([]string, 0, len(hints))

	for _, hint := range hints {
		// The hint is cut before it is painted, so no color is left open.
		name, what, _ := strings.Cut(fit(hint, m.frameWidth()-2), " ")

		piece := ink.tone(console.ToneStrong, name)
		if what != "" {
			piece += " " + ink.faint(what)
		}

		painted = append(painted, piece)
	}

	return "  " + strings.Join(painted, m.apart())
}

// painter paints the parts of a box when color is on, and leaves the text as
// it is when it is off.
type painter struct {
	color bool

	// lines is the tone of the lines of the box.
	lines console.Tone
}

// tone paints text in the tone of console.
func (i painter) tone(tone console.Tone, text string) string {
	if !i.color {
		return text
	}

	return console.Paint(tone, text)
}

// line paints a piece of the lines of the box.
func (i painter) line(text string) string {
	return i.tone(i.lines, text)
}

// accent paints the cursor.
func (i painter) accent(text string) string {
	return i.tone(console.ToneAccent, text)
}

// faint paints what is of no use to the choice, like the keys.
func (i painter) faint(text string) string {
	return i.tone(console.ToneFaint, text)
}

// cell paints a cell in its own tone.
func (i painter) cell(cell console.Cell) string {
	return i.tone(cell.Tone, cell.Text)
}
