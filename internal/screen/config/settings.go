package config

import (
	"slices"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/screen/list"
)

// settingValue is the column of the value, which gives back first.
const settingValue = 1

// settingMinimums is the fewest columns of the tab Settings: the directive,
// its value and the note, which takes more in one version.
func (m Model) settingMinimums() []int {
	if m.scope == "" {
		return []int{33, 8, 28}
	}

	return []int{33, 10, 26}
}

// settingContent returns the rows of the tab Settings in the chosen scope, in
// the sections of the manual.
func (m Model) settingContent() list.Content {
	byName := make(map[string]phpini.SettingValues, len(m.settings.Settings))
	names := make([]string, len(m.settings.Settings))

	for i, setting := range m.settings.Settings {
		byName[setting.Directive], names[i] = setting, setting.Directive
	}

	rows := make([]list.Row, 0, len(names))

	for _, section := range m.manual.Sections(names, m.say("screen.config_section_other")) {
		for _, directive := range section.Directives {
			row := m.changedRow(byName[directive])
			row.Section = section.Title
			rows = append(rows, row)
		}
	}

	return list.Content{
		Header:   m.header("phpini.header_directive"),
		Minimums: m.settingMinimums(),
		Yield:    settingValue,
		Rows:     rows,
		Total:    m.count("screen.config_directives", len(rows)),
	}
}

// changedRow returns the row of a directive with the changes that wait: its
// new value, or that what the user set goes.
func (m Model) changedRow(setting phpini.SettingValues) list.Row {
	row := m.settingRow(m.changedSetting(setting))
	what, waits := m.changeOf(Settings, setting.Directive, setting.SetBy[m.scope])
	_, own := m.pending[changeKey{face: Settings, scope: m.scope, name: setting.Directive}]

	// A change of every version does not reach a PHP without the directive.
	if !waits || (!own && m.scope != "" && setting.Values[m.scope] == nil) {
		return row
	}

	value := console.Cell{Text: m.say("screen.config_removed")}
	if what.value != nil {
		value = m.valueCell(what.value)
	}

	value.Tone = console.ToneGood
	row.Cells[1], row.Cells[2] = value, m.unsaved(row.Cells[2])

	return row
}

// settingRow returns the row of a directive. In every version it says what a
// version without its own value gets, and which give something else; in one,
// what that version gets and who set it. The mark says that the user set it.
func (m Model) settingRow(setting phpini.SettingValues) list.Row {
	var (
		value   console.Cell
		last    console.Cell
		userSet bool
	)

	if m.scope == "" {
		shown := everyValue(setting, m.extensions.Versions)
		userSet = setting.Global != nil

		if shown != nil {
			value = m.valueCell(shown)
		}

		last = m.note(func(version string) (string, bool) {
			return m.otherValue(setting, version, shown)
		})
	} else {
		source := setting.SetBy[m.scope]
		userSet = source == phpini.SettingFromVersion || source == phpini.SettingFromGlobal
		value = m.valueCell(setting.Values[m.scope])
		last = m.setBy(source)
	}

	var mark console.Cell

	if userSet {
		mark = console.Cell{Text: "■", Tone: console.ToneAccent}
		// The tabs of a project leave the value as it is: its mark says enough.
		if m.opts.Project == nil && value.Text != "" && value.Tone != console.ToneFaint {
			value.Tone = console.ToneStrong
		}
	}

	name := setting.Directive

	return list.Row{
		ID:    name,
		Name:  name,
		Mark:  mark,
		Cells: []console.Cell{{Text: name}, value, last},
		Text:  described(name, m.manual.Directive(name)),
	}
}

// otherValue returns the value of version of setting, and whether it is
// another one than shown.
func (m Model) otherValue(setting phpini.SettingValues, version string, shown *string) (string, bool) {
	own := setting.Values[version]
	if own == nil {
		return m.valueCell(own).Text, true
	}

	// Nobody knows yet the value of a version that goes back to the one of its
	// PHP.
	_, said := setting.SetBy[version]

	return m.valueCell(own).Text, said && (shown == nil || *own != *shown)
}

// everyValue returns what a version without its own value of setting gets:
// what the newest version that knows it, and does not set it for itself, gets;
// and when each one does, what the user set for every version. It is nil when
// nothing says it.
func everyValue(setting phpini.SettingValues, versions []string) *string {
	for _, version := range slices.Backward(versions) {
		source, said := setting.SetBy[version]
		if value := setting.Values[version]; value != nil && said && source != phpini.SettingFromVersion {
			return value
		}
	}

	return setting.Global
}

// valueCell returns a value as it shows, the way of phpv ini list: nil is a
// PHP that does not know the directive, and an empty value is written "".
func (m Model) valueCell(value *string) console.Cell {
	if value == nil {
		return console.Cell{Text: m.stateWord(phpini.LoadAbsent), Tone: console.ToneFaint}
	}

	text := cleaned(*value)
	if text == "" {
		return console.Cell{Text: `""`, Tone: console.ToneFaint}
	}

	return console.Cell{Text: text}
}

// cleaned returns value without what a terminal would take as an order: the
// sequences and control characters go, and a tab or a line break is a space.
func cleaned(value string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\r':
			return ' '
		case unicode.IsControl(r):
			return -1
		}

		return r
	}, ansi.Strip(value))
}
