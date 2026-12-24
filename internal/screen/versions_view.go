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

// composerRow names the row of Composer among the rows that a change shows.
const composerRow = "composer"

// versionsBody returns the rows of the tab: the spinner while the first read
// runs, its error when it failed, and the table, Composer and the box under them
// otherwise. The table scrolls when its rows do not fit, and the box goes before
// they do.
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

	lines := slices.Concat([]string{m.versionHeaderLine(layout)}, window, []string{""}, m.composerLines(width, layout))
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

// changes reports whether a change that runs is on the row called name.
func (m Model) changes(name string) bool {
	return m.working() && slices.Contains(m.work.rows, name)
}

// composerLines returns the line of Composer, as a leader line, with the cursor
// in its first column when the cursor is on it.
func (m Model) composerLines(width int, layout picker.Layout) []string {
	lines := m.printed(func(c *console.Console) error { return c.Leader(m.composerLeader(layout)) })
	if len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}

	lines = m.fitted(lines, width)
	if m.versions.onComposer() && len(lines) > 0 && strings.HasPrefix(lines[0], indentation) {
		lines[0] = m.paint(console.ToneAccent, "›") + " " + strings.TrimPrefix(lines[0], indentation)
	}

	return lines
}

// composerLeader returns the leader line of Composer: its release and what is
// out when it is behind, UP TO DATE when it is not, and not installed when it is
// missing. While a change runs on it, the bar or the spinner stands where the
// state does.
func (m Model) composerLeader(layout picker.Layout) console.Leader {
	status := m.versions.overview.Composer
	line := console.Leader{Label: console.Text{Key: "screen.versions_composer"}, LabelTone: console.TonePlain}

	switch {
	case m.changes(composerRow):
		line.Datum = []console.Piece{{Text: console.Value(m.changeState(layout))}}
	case !status.Installed:
		line.Datum = []console.Piece{console.Faint("screen.versions_composer_missing")}
	case status.Behind:
		line.Datum = []console.Piece{
			{Text: console.Value(status.Version + ",")},
			{Text: console.Text{Key: "screen.versions_out", Args: []any{status.Latest}}, Tone: console.ToneWarning},
		}
		line.State = console.Installed()
	case status.Version == "" || status.Latest == "":
		line.State = console.Installed()

		if status.Version != "" {
			line.Datum = []console.Piece{{Text: console.Value(status.Version)}}
		}
	default:
		line.State = console.UpToDate()
	}

	return line
}

// versionBox returns the box under Composer: the name of the row of the cursor,
// and two lines about it.
func (m Model) versionBox(width int) []string {
	title, lines := m.boxTexts()

	return picker.Frame(m.opts.Color, width, title, lines, "")
}

// boxTexts returns the title of the box for the row of the cursor and its two
// lines, each in its tone.
func (m Model) boxTexts() (title string, lines []string) {
	if version, onVersion := m.versions.current(); onVersion {
		return m.text("screen.versions_box_title", version.Minor), m.versionBoxLines(version)
	}

	return m.text("screen.versions_composer"), m.composerBoxLines()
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

// composerBoxLines returns the two lines about Composer.
func (m Model) composerBoxLines() []string {
	status := m.versions.overview.Composer

	if !status.Installed {
		return []string{
			m.text("screen.versions_box_composer_download"),
			m.paint(console.ToneFaint, m.text("screen.versions_box_file")) + "  composer.phar",
		}
	}

	second := m.paint(console.ToneFaint, m.text("screen.versions_box_file")) + "  composer.phar"
	if status.Behind {
		second = m.paint(console.ToneWarning, m.text("screen.versions_box_composer_update", status.Latest))
	}

	return []string{m.text("screen.versions_box_composer_runs"), second}
}
