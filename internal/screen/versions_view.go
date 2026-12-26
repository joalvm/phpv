package screen

import (
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/picker"
	"github.com/joalvm/phpv/internal/versions"
)

// boxRows is how many rows the box under the table takes: its two lines and
// its frame.
const boxRows = 4

// versionsBody returns the rows of the tab: the spinner while the first read
// runs, its error when it failed, and the table and the box under it otherwise.
// The table scrolls when its rows do not fit, and the box goes before they do.
func (m Model) versionsBody() []string {
	v := m.versions

	switch {
	case v.waiting():
		return []string{indentation + v.spinner.View() + " " + m.text("screen.loading_versions")}
	case v.err != nil:
		return m.problemLines(v.err)
	case !v.loaded:
		return nil
	}

	width := m.frameWidth()
	layout := m.versionLayout(width)
	items := m.versionItems(layout)
	window := items[v.top:min(v.top+v.window, len(items))]

	lines := slices.Concat([]string{m.versionHeaderLine(layout)}, window)
	if v.box {
		lines = slices.Concat(lines, []string{""}, m.versionBox(width))
	}

	return lines
}

// versionItems returns the rows of the table, and under them the line of the
// versions that the tab leaves out, when there is one.
func (m Model) versionItems(layout picker.Layout) []string {
	v := m.versions
	shown := v.shown()
	items := make([]string, 0, len(shown)+1)

	for i, version := range shown {
		state := m.stateCell(version)
		if m.changes(version.Minor) {
			state = m.changeState(layout)
		}

		items = append(items, m.versionLine(layout, versionRow{version: version, state: state, selected: i == v.cursor}))
	}

	if hidden := v.hidden(); hidden > 0 {
		text := m.text(m.opts.Translator.Plural("screen.versions_ended", hidden), hidden)
		items = append(items, strings.Repeat(" ", rowMargin+2)+m.paint(console.ToneFaint, text))
	}

	return items
}

// versionBox returns the box under the rows: the name of the row of the cursor,
// and two lines about it.
func (m Model) versionBox(width int) []string {
	title, lines := m.boxTexts()

	return picker.Frame(m.opts.Color, width, title, lines, "")
}

// boxTexts returns the title of the box for the row of the cursor and its two
// lines, each in its tone.
func (m Model) boxTexts() (title string, lines []string) {
	version, _ := m.versions.current()

	return m.text("screen.versions_box_title", version.Minor), m.versionBoxLines(version)
}

// versionBoxLines returns the two lines about a version: what it is or what
// enter does to it, and what is worth knowing.
func (m Model) versionBoxLines(v versions.Version) []string {
	folder := m.paint(console.ToneFaint, m.text("screen.versions_box_folder")) + "  " + v.Folder

	if v.Damaged {
		return []string{m.text("screen.versions_box_damaged", v.Minor), folder}
	}

	if !v.Installed {
		second := m.paint(console.ToneFaint, m.text("screen.versions_box_ready"))
		if v.Support == phpbuild.SupportEOL {
			second = m.paint(console.ToneWarning, m.text("screen.versions_box_ended"))
		}

		return []string{m.text("screen.versions_box_download"), second}
	}

	first := m.text("screen.versions_box_installed")
	if v.Active {
		first = m.text("screen.versions_box_active")
	}

	second := folder
	if v.Behind {
		second = m.paint(console.ToneWarning, m.text("screen.versions_box_update", v.Latest))
	}

	return []string{first, second}
}
