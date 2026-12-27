package syncwindow

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/picker"
	"github.com/joalvm/phpv/internal/project"
	"github.com/joalvm/phpv/internal/screen/window"
)

const (
	// frameRows is what the frame of the box takes of its rows.
	frameRows = 2

	// marked is what a row of the box takes before its cells: the cursor and
	// the mark, "› ● ".
	marked = 4

	// barCells is the width of the bar of a change.
	barCells = 12
)

// boxWidths returns the least width of each column of the box of PHP: the
// name, the patch, the note, and what Enter does.
func boxWidths() []int {
	return []int{10, 9, 22, 23}
}

// boxLines returns the lines of the box of PHP, after the warnings over it and
// an empty line: its frame with the versions that fit, which scroll with the
// cursor, and the lines under it.
func (m Model) boxLines(width int) []string {
	if m.box.reading {
		return append(m.aboveBox(), window.Indentation+m.box.spinner.View()+" "+m.text("screen.loading"))
	}

	above, under := m.around()
	first, shown := m.scrolled(len(above), len(under))

	framed := picker.Frame(m.opts.Color, width, m.question(), m.rowsOfBox(width, first, shown), m.countText())

	return slices.Concat(above, framed, under)
}

// aboveBox returns the warnings over the box, between empty lines: why the box
// opened by itself, and why the published versions are not in it.
func (m Model) aboveBox() []string {
	warned := window.WithoutBlankTop(m.look().Printed(func(out *console.Console) error {
		if m.box.byItself {
			if err := project.PrintRefusal(out, m.opts.Translator, m.report); err != nil {
				return err
			}
		}

		if m.box.unread == nil {
			return nil
		}

		warning := "project.releases_unreadable"
		if m.noneMeets() {
			warning = "project.releases_unreadable_none"
		}

		if err := out.Warning(warning); err != nil {
			return err
		}

		return out.Next("project.releases_unreadable_next")
	}))

	if len(warned) == 0 {
		return []string{""}
	}

	return slices.Concat([]string{""}, warned, []string{""})
}

// noneMeets reports whether no version of the box meets the project.
func (m Model) noneMeets() bool {
	return !m.box.reading && !slices.ContainsFunc(m.box.choices.Choices, func(c project.PHPChoice) bool { return c.Refused.Key == "" })
}

// underBox returns the lines under the box: why composer install would refuse
// the version of the cursor, when it would, and that the change is for every
// terminal.
func (m Model) underBox(width int) []string {
	var texts []string

	if choice, found := m.chosen(); found && choice.Refused.Key != "" {
		texts = append(texts, m.text(choice.Refused.Key, choice.Refused.Args...))
	}

	var lines []string

	for _, text := range append(texts, m.text("project.php_box_detail")) {
		for line := range strings.SplitSeq(ansi.Wrap(ansi.Strip(text), max(width-len(window.Indentation), 1), " "), "\n") {
			lines = append(lines, window.Indentation+m.look().Paint(console.ToneFaint, line))
		}
	}

	return lines
}

// question returns the question of the box: strong while the version of the
// cursor meets the project, as the approved screens draw it.
func (m Model) question() string {
	question := m.text("project.php_box_question")
	if choice, found := m.chosen(); found && choice.Refused.Key != "" {
		return question
	}

	return m.look().Paint(console.ToneStrong, question)
}

// around returns the lines over the box and under it. In a low window the ones
// over it go first, and then the ones under it, so a version always shows.
func (m Model) around() (above, under []string) {
	above, under = m.aboveBox(), m.underBox(m.frameWidth())
	layout, _ := m.layout()

	// The frame needs its two rows and a version.
	const least = frameRows + 1

	if len(above)+len(under)+least > layout.Room {
		above = nil
	}

	if len(under)+least > layout.Room {
		under = nil
	}

	return above, under
}

// scrolled returns the first version that shows and how many do, with above and
// under lines around the box: the ones that fit, with the one of the cursor in
// sight.
func (m Model) scrolled(above, under int) (first, shown int) {
	layout, _ := m.layout()
	total := len(m.box.choices.Choices)
	shown = min(max(layout.Room-above-under-frameRows, 1), total)

	return max(m.box.cursor-shown+1, 0), shown
}

// shownRows returns how many versions the box shows.
func (m Model) shownRows() int {
	above, under := m.around()
	_, shown := m.scrolled(len(above), len(under))

	return shown
}

// rowsOfBox returns the shown rows of the box from first, each with the cursor
// and the mark before its cells.
func (m Model) rowsOfBox(width, first, shown int) []string {
	choices := m.box.choices.Choices

	rows := make([]picker.Row, 0, len(choices))
	for _, choice := range choices {
		rows = append(rows, picker.Row{Cells: choice.Cells})
	}

	grid := picker.NewLayout(nil, rows, boxWidths(), picker.Inside(width)-marked)
	paint := func(cell console.Cell) string {
		if cell.Tone == console.TonePlain {
			return cell.Text
		}

		return m.look().Paint(cell.Tone, cell.Text)
	}

	lines := make([]string, 0, shown)
	for i := first; i < first+shown; i++ {
		cursor, mark := " ", m.look().Paint(console.ToneFaint, "○")
		if choices[i].Active {
			mark = m.look().Paint(console.ToneGood, "●")
		}

		cells := m.cellsOf(choices[i])
		if i == m.box.cursor {
			cursor = m.look().Paint(console.ToneAccent, "›")
			cells[0].Tone = console.ToneStrong
		}

		lines = append(lines, cursor+" "+mark+" "+grid.Line(cells, paint))
	}

	return lines
}

// cellsOf returns the cells of the row of choice: the version that changes
// shows how far its download is in the place of what Enter does.
func (m Model) cellsOf(choice project.PHPChoice) []console.Cell {
	cells := slices.Clone(choice.Cells)
	if m.box.work.Running() && choice.Minor == m.box.changing.Minor {
		cells[len(cells)-1] = console.Cell{Text: m.look().Bar(m.box.work, barCells)}
	}

	return cells
}

// countText returns the bottom of the box: how many versions meet what the
// project asks for, or nothing.
func (m Model) countText() string {
	count := m.box.choices.Count
	if count.Key == "" {
		return ""
	}

	return m.text(count.Key, count.Args...)
}
