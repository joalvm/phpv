package config

import (
	"maps"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/screen/window"
)

// changeKey is the row of a change that waits: the tab, the version of its
// scope, "" for every version, and the name of the row.
type changeKey struct {
	face  Face
	scope string
	name  string
}

// change is what waits for a row: on is whether an extension is turned on, and
// value is what a directive gets, or nil to remove what the user set.
type change struct {
	on    bool
	value *string
}

// Pending returns how many changes of both tabs and every scope are not saved.
func (m Model) Pending() int {
	return len(m.pending)
}

// Changed reports whether the user asked for something that is not saved, or
// dropped something of what a project proposes.
func (m Model) Changed() bool {
	opened := m
	opened.pending = m.proposals()

	if m.loaded {
		opened = opened.prune()
	}

	return !maps.EqualFunc(m.pending, opened.pending, func(a, b change) bool {
		return a.on == b.on && (a.value == b.value || a.value != nil && b.value != nil && *a.value == *b.value)
	})
}

// asked returns the tabs with what waits for the row of at.
func (m Model) asked(at changeKey, what change) Model {
	// Bubble Tea passes the model by value, so a map is never changed in place.
	next := maps.Clone(m.pending)
	if next == nil {
		next = map[changeKey]change{}
	}

	next[at] = what
	m.pending = next

	return m.refresh()
}

// dropped returns the tabs without the change of the row of at.
func (m Model) dropped(at changeKey) Model {
	m.pending = maps.Clone(m.pending)
	delete(m.pending, at)

	return m.refresh()
}

// dropAll returns the tabs without any change of the user, with the ones that a
// project proposes.
func (m Model) dropAll() Model {
	m.pending = m.proposals()

	return m.refresh()
}

// turn asks, in the chosen scope, for the opposite of what the extension of
// the cursor will use, or drops what the user asked for it before. One that no
// setting gives the project, that PHP builds in, or that the version does not
// have, takes no change.
func (m Model) turn() (Model, tea.Cmd) {
	row, found := m.lists[Extensions].Current()
	if !found {
		return m, nil
	}

	if why, refused := m.refusal(row.ID); refused {
		return m, noticed(window.NoticeMsg{Kind: window.Warning, Text: why})
	}

	at := changeKey{face: Extensions, scope: m.scope, name: row.ID}
	if _, waits := m.pending[at]; waits {
		return m.dropped(at), nil
	}

	extension, found := m.extension(row.ID)
	if !found {
		return m, nil
	}

	state := m.stateIn(m.turnedExtension(extension))
	if state == phpini.LoadBuiltIn {
		return m, notice(window.Warning, "screen.extension_built_in", row.ID)
	}

	if state == phpini.LoadAbsent {
		return m, notice(window.Warning, "screen.extension_absent", row.ID, m.scope)
	}

	return m.asked(at, change{on: state == phpini.LoadOff}), nil
}

// remove drops, for the directive of the cursor, the value that waits in the
// chosen scope or, with none, asks to remove what the user set there.
func (m Model) remove() Model {
	row, found := m.lists[Settings].Current()
	if !found {
		return m
	}

	at := changeKey{face: Settings, scope: m.scope, name: row.ID}

	switch waits, changed := m.pending[at]; {
	case changed && waits.value != nil:
		return m.dropped(at)
	case changed || m.stored(at) == nil:
		return m
	}

	return m.asked(at, change{})
}

// notice returns the command that tells the screen the text of key.
func notice(kind window.NoticeKind, key string, args ...any) tea.Cmd {
	return noticed(window.NoticeMsg{Kind: kind, Text: console.Text{Key: key, Args: args}})
}

// extension returns what was read of the extension called name.
func (m Model) extension(name string) (phpini.LoadedRow, bool) {
	at := slices.IndexFunc(m.extensions.Extensions, func(e phpini.LoadedRow) bool { return e.Name == name })
	if at < 0 {
		return phpini.LoadedRow{}, false
	}

	return m.extensions.Extensions[at], true
}

// setting returns what was read of the directive called name.
func (m Model) setting(name string) (phpini.SettingValues, bool) {
	at := slices.IndexFunc(m.settings.Settings, func(s phpini.SettingValues) bool { return s.Directive == name })
	if at < 0 {
		return phpini.SettingValues{}, false
	}

	return m.settings.Settings[at], true
}

// stored returns the value that the layer of the scope of at holds for its
// directive, as the user wrote it, or nil when they did not set it there. What
// PHP gives back may be another text, and nothing for a directive that it does
// not know.
func (m Model) stored(at changeKey) *string {
	setting, found := m.setting(at.name)

	switch {
	case !found:
		return nil
	case at.scope == "":
		return setting.Global
	}

	return setting.Layers[at.scope]
}

// prune returns the tabs without the changes that a read says are saved, and
// without those of a version or a row that is gone. The changes of every
// version go first, for what waits there counts for each version.
func (m Model) prune() Model {
	waiting := map[changeKey]change{}

	for _, everywhere := range []bool{true, false} {
		for at, what := range m.pending {
			if (at.scope == "") == everywhere && m.stillWaits(at, what, waiting) {
				waiting[at] = what
			}
		}
	}

	m.pending = waiting

	return m
}

// stillWaits reports whether saving the change of at would still change what
// the layers hold. waiting has the changes of every version that still wait.
func (m Model) stillWaits(at changeKey, what change, waiting map[changeKey]change) bool {
	if at.scope != "" && !slices.Contains(m.extensions.Versions, at.scope) {
		return false
	}

	if at.face == Settings {
		return m.settingWaits(at, what.value)
	}

	return m.turnWaits(at, what.on, waiting)
}

// turnWaits reports whether the layers do not hold yet that the extension of
// at is turned on or off, as on says.
func (m Model) turnWaits(at changeKey, on bool, waiting map[changeKey]change) bool {
	extension, found := m.extension(at.name)

	switch {
	case !found:
		return false
	case at.scope == "":
		return extension.Global == nil || *extension.Global != on
	}

	state := extension.States[at.scope]
	if state == phpini.LoadBuiltIn {
		return false
	}

	everywhere, toAll := waiting[changeKey{face: Extensions, name: at.name}]
	follows := extension.SetBy[at.scope] != phpini.SettingFromVersion
	used := state != phpini.LoadOff && state != phpini.LoadAbsent

	return used != on || (toAll && follows && everywhere.on != on)
}

// settingWaits reports whether the layer of the scope of at does not hold
// value yet, where nil is no value.
func (m Model) settingWaits(at changeKey, value *string) bool {
	if _, found := m.setting(at.name); !found {
		return false
	}

	stored := m.stored(at)
	if stored == nil || value == nil {
		return stored != value
	}

	return *stored != *value
}
