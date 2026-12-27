package config

import (
	"maps"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
)

// A row shows what it will be once the changes are saved. These functions work
// that out from what was read, the way phpini applies each change.

// turnedExtension returns extension as the changes that wait would leave it. A
// change of every version reaches the ones without their own setting.
func (m Model) turnedExtension(extension phpini.LoadedRow) phpini.LoadedRow {
	everywhere, toAll := m.pending[changeKey{face: Extensions, name: extension.Name}]
	extension.States, extension.SetBy = maps.Clone(extension.States), maps.Clone(extension.SetBy)

	if toAll {
		extension.Global = &everywhere.on
	}

	for _, version := range m.extensions.Versions {
		own, changed := m.pending[changeKey{face: Extensions, scope: version, name: extension.Name}]

		switch {
		case changed:
			extension.States[version] = turned(extension.States[version], own.on)
			extension.SetBy[version] = sourceOf(own.on, extension.Global)
		case toAll && extension.SetBy[version] != phpini.SettingFromVersion:
			extension.States[version] = turned(extension.States[version], everywhere.on)
			extension.SetBy[version] = phpini.SettingFromGlobal
		}
	}

	return extension
}

// turned returns the state that a PHP in state has once its extension is
// turned on or off.
func turned(state phpini.LoadState, on bool) phpini.LoadState {
	switch {
	case state == phpini.LoadBuiltIn:
		return state
	case on && state == phpini.LoadOff:
		return phpini.LoadActive
	case on && state == phpini.LoadAbsent:
		return phpini.LoadMissing
	case on:
		return state
	case state == phpini.LoadMissing || state == phpini.LoadAbsent:
		return phpini.LoadAbsent
	}

	return phpini.LoadOff
}

// sourceOf returns who says on for a version once it asks for it: a version
// keeps its own setting only when it differs from the one of every version.
func sourceOf(on bool, global *bool) string {
	switch {
	case (global != nil && *global) != on:
		return phpini.SettingFromVersion
	case global != nil:
		return phpini.SettingFromGlobal
	}

	return phpini.SettingFromBase
}

// changedSetting returns setting as the changes that wait would leave it. A
// change of every version reaches the ones without their own value.
func (m Model) changedSetting(setting phpini.SettingValues) phpini.SettingValues {
	everywhere, toAll := m.pending[changeKey{face: Settings, name: setting.Directive}]
	setting.Values, setting.SetBy = maps.Clone(setting.Values), maps.Clone(setting.SetBy)

	if toAll {
		setting.Global = everywhere.value
	}

	for _, version := range m.settings.Versions {
		own, changed := m.pending[changeKey{face: Settings, scope: version, name: setting.Directive}]

		switch {
		case changed && own.value != nil:
			setting.Values[version], setting.SetBy[version] = own.value, phpini.SettingFromVersion
		case changed, toAll && setting.SetBy[version] != phpini.SettingFromVersion:
			inherit(setting, version)
		}
	}

	return setting
}

// inherit leaves version with the value of every version. With none, it gets
// the one of its PHP, which was not read: nobody says it then. A PHP that does
// not know the directive still has no value.
func inherit(setting phpini.SettingValues, version string) {
	if setting.Global == nil {
		delete(setting.SetBy, version)

		return
	}

	setting.SetBy[version] = phpini.SettingFromGlobal
	if setting.Values[version] != nil {
		setting.Values[version] = setting.Global
	}
}

// changeOf returns the change that the row called name shows as not saved in
// the chosen scope: its own, or in a version the one of every version, when
// source says that the version has no setting of its own.
func (m Model) changeOf(face Face, name, source string) (change, bool) {
	if own, waits := m.pending[changeKey{face: face, scope: m.scope, name: name}]; waits {
		return own, true
	}

	if m.scope == "" || source == phpini.SettingFromVersion {
		return change{}, false
	}

	everywhere, waits := m.pending[changeKey{face: face, name: name}]

	return everywhere, waits
}

// unsaved returns the last cell of a row with a change: that it is not saved
// and, in every version, the ones that last says will give something else.
func (m Model) unsaved(last console.Cell) console.Cell {
	word := m.say("screen.config_unsaved")

	if m.scope != "" || last.Text == "" {
		return console.Cell{Text: word, Tone: console.ToneWarning}
	}

	// A cell has one tone, so this one carries its own two.
	return console.Cell{Text: m.paint(console.ToneWarning, word) + m.paint(console.ToneFaint, ", "+last.Text)}
}
