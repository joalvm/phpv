package screen

import (
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/screen/list"
	"github.com/joalvm/phpv/internal/versions"
)

// columnState is the column of the list that holds the state of a version,
// which is the last of its four: the version, the patch, the support and the
// state.
const columnState = 3

// versionsContent returns what the tab lists: every version, newest first.
func (m Model) versionsContent() list.Content {
	rows := make([]list.Row, 0, len(m.versions.overview.Versions))

	for _, version := range m.versions.overview.Versions {
		rows = append(rows, m.versionRow(version))
	}

	return list.Content{
		Header: []string{
			m.text("screen.versions_column_version"),
			m.text("screen.versions_column_patch"),
			m.text("screen.versions_column_support"),
			m.text("screen.versions_column_state"),
		},
		Minimums: []int{8, 9, 20, 17},
		Rows:     rows,
	}
}

// versionRow returns the row of a version.
func (m Model) versionRow(v versions.Version) list.Row {
	return list.Row{
		ID:    v.Minor,
		Name:  v.Minor,
		Mark:  versionMark(v),
		Cells: []console.Cell{{Text: v.Minor}, {Text: v.Patch}, m.supportCell(v.Support), m.stateCell(v)},
		Text:  m.versionText(v),
	}
}

// versionMark returns the mark of a version: a problem for a damaged one, and
// otherwise whether it is installed.
func versionMark(v versions.Version) console.Cell {
	if v.Damaged {
		return console.Cell{Text: "!", Tone: console.ToneBad}
	}

	return installedMarks()[v.Installed]
}

// stateCell returns the state of v: its word in its own tone, and after a
// comma on the active one, or alone on another, the patch that is out. A row
// that a change runs on shows its bar instead.
func (m Model) stateCell(v versions.Version) console.Cell {
	switch {
	case m.changes(v.Minor):
		return console.Cell{Text: m.changeBar(max(m.versions.list.ColumnWidth(columnState)-beside, 0))}
	case v.Damaged:
		return console.Cell{Text: m.stateWord(console.Problem(), m.text(console.Problem().Key()))}
	case v.Active:
		return console.Cell{Text: m.activeState(v)}
	case v.Behind:
		return console.Cell{Text: m.text("screen.versions_out", v.Latest), Tone: console.ToneWarning}
	case v.Installed:
		return console.Cell{Text: m.stateWord(console.Installed(), m.text("screen.versions_state_installed"))}
	}

	return console.Cell{Text: m.text("screen.versions_state_available"), Tone: console.ToneFaint}
}

// activeState returns the state of the active version v, with the patch that
// is out after a comma when there is one.
func (m Model) activeState(v versions.Version) string {
	word := m.text(console.Active().Key())
	if !v.Behind {
		return m.stateWord(console.Active(), word)
	}

	out := m.text("screen.versions_out", v.Latest)

	return m.stateWord(console.Active(), word+",") + " " + m.paint(console.ToneWarning, out)
}

// stateWord returns word in the tone of state when the screen has color.
func (m Model) stateWord(state console.State, word string) string {
	if !m.opts.Color {
		return word
	}

	return state.Paint(word)
}
