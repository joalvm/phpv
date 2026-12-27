package config

import (
	"slices"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/screen/list"
)

// extensionMinimums is the fewest columns of the tab Extensions: the name,
// what PHP uses and the note.
func extensionMinimums() []int {
	return []int{14, 12, 43}
}

// extensionContent returns the rows of the tab Extensions: every one in the
// chosen scope, by name, or for a project the ones that it asks for first.
func (m Model) extensionContent() list.Content {
	content := list.Content{Header: m.header("phpini.header_extension"), Minimums: extensionMinimums()}

	if m.opts.Project == nil {
		content.Rows = m.everyRow()
	} else {
		content.Header[2] = m.say("project.column_asked_for_by")
		content.Rows = m.projectRows()
	}

	content.Total = m.count("screen.config_extensions", len(content.Rows))

	return content
}

// everyRow returns the row of each extension, with the change that waits for
// it.
func (m Model) everyRow() []list.Row {
	rows := make([]list.Row, len(m.extensions.Extensions))

	for i, extension := range m.extensions.Extensions {
		rows[i] = m.extensionRow(m.turnedExtension(extension))

		if what, waits := m.turning(extension); waits {
			rows[i].Cells[1] = console.Cell{Text: m.say(what.turnWord()), Tone: console.ToneGood}
			rows[i].Cells[2] = m.unsaved(rows[i].Cells[2])
		}
	}

	return rows
}

// turning returns the change that waits for extension in the chosen scope, when
// it changes what PHP does with it. A PHP that builds it in never changes, and
// turning off what a version does not have changes nothing there.
func (m Model) turning(extension phpini.LoadedRow) (change, bool) {
	was := extension.States[m.scope]
	what, waits := m.changeOf(Extensions, extension.Name, extension.SetBy[m.scope])

	return what, waits && was != phpini.LoadBuiltIn && (what.on || was != phpini.LoadAbsent)
}

// turnWord returns the key of the word of an extension that waits to be turned
// on or off.
func (c change) turnWord() string {
	if c.on {
		return "screen.config_turns_on"
	}

	return "screen.config_turns_off"
}

// header returns the names of the columns: the one of the rows, what PHP uses
// in the scope, and the note or who set it.
func (m Model) header(name string) []string {
	if m.scope == "" {
		return []string{m.say(name), m.say("screen.config_in_every"), m.say("screen.config_note")}
	}

	return []string{m.say(name), m.say("screen.config_in_version", m.scope), m.say("screen.config_set_by")}
}

// extensionRow returns the row of an extension. In every version it says what
// a version without its own setting uses, and which give something else; in
// one, what that version uses and who set it.
func (m Model) extensionRow(extension phpini.LoadedRow) list.Row {
	var last console.Cell

	state := m.stateIn(extension)

	if m.scope == "" {
		last = m.note(func(version string) (string, bool) {
			return m.stateWord(extension.States[version]), extension.States[version] != state
		})
	} else {
		last = m.setBy(extension.SetBy[m.scope])
	}

	mark, tone := look(state)

	return list.Row{
		ID:    extension.Name,
		Name:  extension.Name,
		Mark:  mark,
		Cells: []console.Cell{{Text: extension.Name}, {Text: m.stateWord(state), Tone: tone}, last},
		Text:  described(extension.Name, m.manual.Extension(extension.Name)),
	}
}

// stateIn returns what the chosen scope uses of extension.
func (m Model) stateIn(extension phpini.LoadedRow) phpini.LoadState {
	if m.scope == "" {
		return everyState(extension, m.extensions.Versions)
	}

	return extension.States[m.scope]
}

// everyState returns what a version without its own setting of extension uses:
// built in when every version that has it builds it in; otherwise what the
// newest version that has it, and does not set it for itself, gives; and when
// each one does, what the user set for every version.
func everyState(extension phpini.LoadedRow, versions []string) phpini.LoadState {
	has := func(version string) bool { return extension.States[version] != phpini.LoadAbsent }
	builtIn := func(version string) bool { return extension.States[version] == phpini.LoadBuiltIn }

	if slices.ContainsFunc(versions, builtIn) && !slices.ContainsFunc(versions, func(v string) bool { return has(v) && !builtIn(v) }) {
		return phpini.LoadBuiltIn
	}

	for _, version := range slices.Backward(versions) {
		if has(version) && !builtIn(version) && extension.SetBy[version] != phpini.SettingFromVersion {
			return extension.States[version]
		}
	}

	if extension.Global != nil && *extension.Global {
		return phpini.LoadActive
	}

	return phpini.LoadOff
}

// look returns the mark of a state and the tone of its word.
func look(state phpini.LoadState) (console.Cell, console.Tone) {
	mark, tone := console.Cell{Text: "□", Tone: console.ToneFaint}, console.ToneFaint

	switch state {
	case phpini.LoadBuiltIn:
		mark, tone = console.Cell{Text: "●", Tone: console.ToneGood}, console.TonePlain
	case phpini.LoadActive:
		mark, tone = console.Cell{Text: "■", Tone: console.ToneAccent}, console.ToneGood
	case phpini.LoadNotLoaded:
		mark, tone = console.Cell{Text: "!", Tone: console.ToneBad}, console.ToneBad
	case phpini.LoadMissing:
		mark, tone = console.Cell{Text: "!", Tone: console.ToneWarning}, console.ToneWarning
	case phpini.LoadOff, phpini.LoadAbsent:
		// A PHP that does not use it has the faint square.
	}

	return mark, tone
}

// stateWord returns the word of a state, the one of phpv ext list.
func (m Model) stateWord(state phpini.LoadState) string {
	return m.say("phpini.load_" + string(state))
}

// described returns the text under the rows: the name and the line of the
// manual, or nothing when the manual has none.
func described(name, line string) string {
	if line == "" {
		return ""
	}

	return name + ": " + line
}
