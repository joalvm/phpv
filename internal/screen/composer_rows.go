package screen

import (
	"strings"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/screen/list"
)

const (
	// composerRow names the row of Composer, in the list and among the rows
	// that a change shows.
	composerRow = "composer"

	// composerName is the name of the package of Composer.
	composerName = "composer/composer"

	// columnComposerState is the column of the list that holds the state.
	columnComposerState = 2
)

// composerContent returns what the tab lists: Composer, and under it its
// global packages.
func (m Model) composerContent() list.Content {
	packages := m.composer.packages
	rows := []list.Row{m.composerListRow()}
	globals := m.text("screen.composer_globals")

	for _, global := range packages {
		rows = append(rows, m.packageRow(globals, global))
	}

	if row, adding := m.addingRow(globals); adding {
		rows = append(rows, row)
	}

	if len(rows) == 1 {
		rows = append(rows, list.Row{Section: globals, Empty: m.text("screen.composer_none")})
	}

	return list.Content{
		Header: []string{
			m.text("screen.composer_column_package"),
			m.text("screen.composer_column_version"),
			m.text("screen.composer_column_state"),
		},
		Minimums: []int{26, 9, 34},
		Rows:     rows,
		Total:    m.text(m.opts.Translator.Plural("screen.composer_packages", len(packages)), len(packages)),
	}
}

// addingRow returns the row of the global package that Composer is adding, the
// last one of section, and false when it adds none.
func (m Model) addingRow(section string) (list.Row, bool) {
	work := m.work.composer
	if work == nil || !work.adds {
		return list.Row{}, false
	}

	state, _ := m.changingState(work.row)

	return list.Row{
		ID:      work.row,
		Section: section,
		Name:    work.name,
		Mark:    installedMarks()[false],
		Cells:   []console.Cell{{Text: work.name}, {}, state},
	}, true
}

// composerListRow returns the row of Composer. Its version is the release that
// an install would bring while it is not installed.
func (m Model) composerListRow() list.Row {
	status := m.composer.status
	version := status.Version

	if !status.Installed {
		version = status.Latest
	}

	return list.Row{
		ID:      composerRow,
		Section: m.text("screen.tab_composer"),
		Name:    composerName,
		Mark:    installedMarks()[status.Installed],
		Cells:   []console.Cell{{Text: composerName}, {Text: version}, m.composerState()},
		Text:    m.composerText(),
	}
}

// installedMarks returns the marks of a row, by whether what it lists is
// installed.
func installedMarks() map[bool]console.Cell {
	return map[bool]console.Cell{
		true:  {Text: "●", Tone: console.ToneGood},
		false: {Text: "○", Tone: console.ToneFaint},
	}
}

// composerState returns the state of Composer, or the bar of the change that
// runs on it. It says nothing that is not known: without the latest release,
// or without the installed one, there is no state.
func (m Model) composerState() console.Cell {
	status := m.composer.status

	if cell, changing := m.changingState(composerRow); changing {
		return cell
	}

	switch {
	case m.changes(composerRow):
		return console.Cell{Text: m.changeBar(max(m.composer.list.ColumnWidth(columnComposerState)-beside, 0))}
	case status.Latest == "":
		return console.Cell{}
	case !status.Installed:
		return console.Cell{Text: m.text("screen.composer_state_available"), Tone: console.ToneFaint}
	case status.Behind:
		return console.Cell{Text: m.text("screen.composer_state_out", status.Latest), Tone: console.ToneWarning}
	case status.Version != "":
		return console.Cell{Text: m.text("screen.composer_state_current"), Tone: console.ToneGood}
	}

	return console.Cell{}
}

// composerText returns the text under the list on the row of Composer: which
// PHP runs it, or where it comes from while it is not installed.
func (m Model) composerText() string {
	status := m.composer.status
	name := strings.TrimSpace("Composer " + status.Version)

	switch {
	case !status.Installed:
		return m.text("screen.composer_line_missing")
	case !m.header.read:
		return ""
	case m.header.active == "":
		return m.text("screen.composer_line_no_php", name)
	}

	return m.text("screen.composer_line_installed", name, m.header.active)
}

// packageRow returns the row of a global package in section.
func (m Model) packageRow(section string, global composer.GlobalPackage) list.Row {
	return list.Row{
		ID:      packagePrefix + global.Name,
		Section: section,
		Name:    global.Name,
		Mark:    installedMarks()[global.Installed],
		Cells:   []console.Cell{{Text: global.Name}, {Text: global.Version}, m.packageState(global.Name)},
		Text:    m.packageText(global),
	}
}

// packageText returns the text under the list on the row of a global package:
// its name and its description, and the commands that it adds. A package of
// which Composer says nothing has none.
func (m Model) packageText(global composer.GlobalPackage) string {
	var text string

	if description := global.Description; description != "" {
		if !strings.ContainsAny(description[len(description)-1:], ".!?") {
			description += "."
		}

		text = m.text("screen.composer_line_package", global.Name, description)
	}

	count := len(global.Commands)
	if count == 0 {
		return text
	}

	if text == "" {
		text = global.Name + "."
	}

	key := m.opts.Translator.Plural("screen.composer_line_commands", count)

	return text + " " + m.text(key, strings.Join(global.Commands, ", "))
}
