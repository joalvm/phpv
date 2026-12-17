package matrix

import (
	"strings"
)

// margin is the space at the left of the lines of the matrix that are no row of
// its grid.
const margin = 2

// Hint is a key and what it does, as the footer of the screen and its list of
// keys show them, in the user's language.
type Hint struct {
	Key  string
	Word string
}

// Body returns the lines of the matrix: the spinner while the layers are
// being read, and then the grid, with the filter under it, or the spinner of
// the apply. How many changes wait is no line of it: PendingText says it, and
// the screen shows it as it can, as it does with Err, which leaves no line here.
func (m Model) Body() []string {
	switch {
	case m.err != nil:
		return nil
	case !m.loaded:
		return []string{strings.Repeat(" ", margin) + m.spinner.View() + " " + m.text("screen.loading")}
	}

	return append(m.grid(), m.tail()...)
}

// grid returns the grid of the current tab: its head, and the rows from
// the first one drawn, as many as fit, with the mark of the cursor on one.
func (m Model) grid() []string {
	pos := m.position()
	data := m.data(m.face)
	lay := layoutOf(data, m.width, pos.left, m.painter())
	lines := []string{lay.head()}

	for i := pos.top; i < min(pos.top+m.rowRoom(), len(data.visible)); i++ {
		cursor := -1
		if i == pos.row {
			cursor = pos.col
		}

		lines = append(lines, lay.line(data.row(i), cursor))
	}

	return lines
}

// tail returns the lines under the grid: the filter, while there is one, and
// the spinner of an apply.
func (m Model) tail() []string {
	var lines []string

	if view := m.position().search.view(m.width - margin - rightMargin); view != "" {
		lines = append(lines, strings.Repeat(" ", margin)+view)
	}

	if m.applying {
		lines = append(lines, strings.Repeat(" ", margin)+m.spinner.View()+" "+m.text("screen.applying"))
	}

	return lines
}

// Hints returns the keys of the footer that work now: the ones of the tab,
// or the ones of the cell or the filter that the user types in, and none
// while the changes apply or without layers.
func (m Model) Hints() []Hint {
	switch {
	case m.applying, m.err != nil:
		return nil
	case m.edit.open:
		return m.hints("enter", "screen.word_keep", "esc", "screen.word_drop")
	case m.position().search.typing:
		return m.hints("enter", "screen.word_keep", "esc", "screen.word_clear")
	case m.face == Settings:
		return m.hints("enter", "screen.word_edit", "ctrl+s", "screen.word_save", "/", "screen.word_search")
	}

	return m.hints(m.text("screen.name_space"), "screen.word_change", "ctrl+s", "screen.word_save", "/", "screen.word_search")
}

// hints returns the hints of the pairs of a key and the key of its word.
func (m Model) hints(pairs ...string) []Hint {
	hints := make([]Hint, 0, len(pairs)/2)

	for i := 0; i+1 < len(pairs); i += 2 {
		hints = append(hints, Hint{Key: pairs[i], Word: m.text(pairs[i+1])})
	}

	return hints
}

// Keys returns every key of the matrix with what it does, for the list that
// the screen shows.
func (m Model) Keys() []Hint {
	bindings := m.keys.list()
	hints := make([]Hint, 0, len(bindings))

	for _, binding := range bindings {
		help := binding.Help()

		label := help.Key
		if label == "space" {
			label = m.text("screen.name_space")
		}

		hints = append(hints, Hint{Key: label, Word: m.text(help.Desc)})
	}

	return hints
}

// text returns the text of key in the user's language.
func (m Model) text(key string, args ...any) string {
	return m.opts.Translator.Text(key, args...)
}
