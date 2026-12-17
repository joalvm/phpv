package matrix

import (
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
)

// Project is what the matrix knows of the project of the folder that phpv runs
// in, which the screen reads and gives it: whether there is one, and who asks
// for each extension, by the names that a sentence says.
type Project struct {
	Present bool
	Asked   map[string][]string
}

// Note is what the box below the grid says of the row of the cursor: the name
// of the row, and one line about it. A grid with no row has none of them.
type Note struct {
	Title string
	Line  string
}

// Know returns the matrix that knows project, from the next time it draws.
func (m Model) Know(project Project) Model {
	m.project = project

	return m
}

// Note returns what the box says of the row of the cursor, in a line of room
// columns when its words let it: it names as many of the packages that ask for an
// extension as fit there, and says that there are more.
func (m Model) Note(room int) Note {
	data := m.data(m.face)
	if !m.loaded || len(data.visible) == 0 {
		return Note{}
	}

	name := data.row(m.position().row).name
	if m.face == Settings {
		return Note{Title: name, Line: m.settingNote(name)}
	}

	return Note{Title: name, Line: m.extensionNote(name, room)}
}

// PendingText says how many changes wait for ctrl+s, and is empty when none do.
func (m Model) PendingText() string {
	if len(m.pending) == 0 {
		return ""
	}

	return m.text(m.opts.Translator.Plural("screen.pending", len(m.pending)), len(m.pending))
}

// extensionNote says who asks for the extension name in the project, and what
// the versions do in another way than the global layer, as the layers say it
// now, with the changes that wait for ctrl+s left out. When there is nothing of
// both to say, it says what the global layer does.
func (m Model) extensionNote(name string, room int) string {
	i := slices.IndexFunc(m.extensions.Extensions, func(row phpini.ExtensionRow) bool { return row.Name == name })
	if i < 0 {
		return ""
	}

	row := m.extensions.Extensions[i]
	versions := strings.Join(m.versionNotes(row), " ")

	switch {
	case m.project.Present:
		return m.askedNote(m.project.Asked[name], versions, room)
	case versions != "":
		return versions
	case row.Global == phpini.ExtensionOn:
		return m.text("screen.note_on_global")
	}

	return m.text("screen.note_nowhere")
}

// askedNote says which askers the extension has in the project, and then what
// versions says. It names as many of them as room columns let it, and one at least.
func (m Model) askedNote(askers []string, versions string, room int) string {
	if len(askers) == 0 {
		return strings.TrimSpace(m.text("screen.note_not_asked") + " " + versions)
	}

	key := m.opts.Translator.Plural("screen.note_asked", len(askers))

	for shown := len(askers); ; shown-- {
		asked := m.text(key, console.Names(askers).FirstIn(m.opts.Translator, shown))

		line := strings.TrimSpace(asked + " " + versions)
		if shown == 1 || console.Width(line) <= room {
			return line
		}
	}
}

// versionNotes says which versions have the extension off, which have it on and
// which have no DLL of it, among the ones where that is not what the global layer
// does.
func (m Model) versionNotes(row phpini.ExtensionRow) []string {
	var off, on, missing []string

	globalOn := row.Global == phpini.ExtensionOn

	for _, version := range m.extensions.Versions {
		switch state := row.Effective[version]; {
		case state == phpini.EffectiveMissing:
			missing = append(missing, version)
		case (state == phpini.EffectiveOn) == globalOn:
		case state == phpini.EffectiveOn:
			on = append(on, version)
		default:
			off = append(off, version)
		}
	}

	return slices.Concat(m.listed("screen.note_off", off), m.listed("screen.note_on", on), m.listed("screen.note_no_dll", missing))
}

// listed returns the sentence of key for the versions, or none when there are
// none. The key is the name of the count, as Plural takes it.
func (m Model) listed(key string, versions []string) []string {
	if len(versions) == 0 {
		return nil
	}

	return []string{m.text(m.opts.Translator.Plural(key, len(versions)), console.Names(versions).In(m.opts.Translator))}
}

// described returns the key of the text that says what directive does, for the
// ones that the first global layer sets, and none for any other.
func described(directive string) string {
	if directive == "memory_limit" {
		return "screen.note_memory_limit"
	}

	return ""
}

// settingNote says what the directive does, for the ones that the first global
// layer sets, and for any other where its value comes from.
func (m Model) settingNote(directive string) string {
	if key := described(directive); key != "" {
		return m.text(key)
	}

	i := slices.IndexFunc(m.settings.Settings, func(row phpini.SettingRow) bool { return row.Directive == directive })
	if i < 0 {
		return ""
	}

	return m.sourceNote(m.settings.Settings[i])
}

// sourceNote says which layer gives the value of row: the one of the version
// that the value is of, or else the global one, or else the versions that set
// it. It reads the layers as they are saved.
func (m Model) sourceNote(row phpini.SettingRow) string {
	var setters []string

	active := m.settings.EffectiveVersion

	switch {
	case active != nil && row.Layers[*active] != nil:
		setters = []string{*active}
	case row.Global != nil:
		return m.text("screen.note_sets_global")
	default:
		setters = slices.DeleteFunc(slices.Clone(m.settings.Versions), func(version string) bool { return row.Layers[version] == nil })
	}

	if len(setters) == 0 {
		return m.text("screen.note_sets_none")
	}

	return m.text(m.opts.Translator.Plural("screen.note_sets", len(setters)), console.Names(setters).In(m.opts.Translator))
}
