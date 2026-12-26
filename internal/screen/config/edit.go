package config

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
)

const (
	// extensionDirective is the directive that phpv sets itself: no layer can
	// hold it, as phpini says.
	extensionDirective = "extension_dir"

	// caret marks where the next character that the user types goes.
	caret = "_"

	// valueOffset is what a row has before the column of its value, beside the
	// column of its name: the indentation, the cursor and the mark of the list,
	// and the space between two columns.
	valueOffset = 8

	// cursorStart is how the line of the row of the cursor starts.
	cursorStart = indentation + "› "
)

// editor is the text input that opens over the value of a row of Settings:
// whether it is open and the change that it makes. The input only keeps the
// text and the place of the caret; the tabs draw both.
type editor struct {
	input textinput.Model
	open  bool
	at    changeKey
}

// newEditor returns a closed editor.
func newEditor() editor {
	input := textinput.New()
	input.Prompt = ""
	input.SetVirtualCursor(false)

	return editor{input: input}
}

// begin opens the editor on the change of at, with value in it and the caret
// at its end.
func (e editor) begin(at changeKey, value string) editor {
	e.open, e.at = true, at
	e.input.SetValue(value)
	e.input.CursorEnd()
	_ = e.input.Focus()

	return e
}

// end closes the editor and drops its text.
func (e editor) end() editor {
	e.open = false
	e.input.Blur()
	e.input.Reset()

	return e
}

// openEditor opens the editor over the value of the directive of the cursor:
// the value that waits, else the one that the scope holds, else the one that
// the row shows.
func (m Model) openEditor() Model {
	row, found := m.lists[Settings].Current()
	if !found {
		return m
	}

	at := changeKey{face: Settings, scope: m.scope, name: row.ID}
	value := m.pending[at].value

	if value == nil {
		value = m.stored(at)
	}

	if setting, known := m.setting(row.ID); known && value == nil {
		setting = m.changedSetting(setting)

		if m.scope == "" {
			value = everyValue(setting, m.settings.Versions)
		} else {
			value = setting.Values[m.scope]
		}
	}

	text := ""
	if value != nil {
		text = *value
	}

	m.edit = m.edit.begin(at, text)

	return m
}

// edited applies a key while the editor is open: enter keeps the value, esc
// drops the edit, and every other key edits the text.
func (m Model) edited(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		return m.keepEdit()
	case "esc":
		m.edit = m.edit.end()
	default:
		m.edit.input, _ = m.edit.input.Update(msg)
	}

	return m, nil
}

// keepEdit makes the text of the editor the change of its row; the value that
// the scope already holds leaves none. A value that breaks a rule stays in the
// editor, with the reason as a notice.
func (m Model) keepEdit() (Model, tea.Cmd) {
	at, value := m.edit.at, m.edit.input.Value()

	if reason := refusal(at.name, value); reason != "" {
		return m, notice(Problem, reason)
	}

	m.edit = m.edit.end()

	if stored := m.stored(at); stored != nil && *stored == value {
		return m.dropped(at), nil
	}

	return m.asked(at, change{value: &value}), nil
}

// refusal returns the key of the text that tells why value cannot be the
// value of directive, or an empty string when it can. It follows the rules
// of phpini, in their order.
func refusal(directive, value string) string {
	switch {
	case directive == extensionDirective:
		return "screen.edit_extension_dir"
	case strings.ContainsAny(value, "\r\n"):
		return "screen.edit_line_break"
	case strings.Contains(value, `"`):
		return "screen.edit_double_quote"
	}

	return ""
}

// pasteValue adds a paste to the value, which cannot hold a line break.
func (m Model) pasteValue(msg tea.PasteMsg) (Model, tea.Cmd) {
	if strings.ContainsAny(msg.Content, "\r\n") {
		return m, notice(Problem, "screen.edit_line_break")
	}

	m.edit.input, _ = m.edit.input.Update(msg)

	return m, nil
}

// withEditor returns lines with the text of the editor over the value and the
// last column of the row of the cursor.
func (m Model) withEditor(lines []string) []string {
	at := valueOffset + m.lists[Settings].ColumnWidth(0)
	row := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(ansi.Strip(line), cursorStart) })

	if row >= 0 {
		before := ansi.Truncate(lines[row], at, "")
		gap := strings.Repeat(" ", max(at-console.Width(before), 0))
		lines[row] = before + gap + m.typed(m.width-at)
	}

	return lines
}

// typed returns the text of the editor with its caret, in room columns: a
// longer text shows the part around the caret, half of the room after it at
// most, with … where it goes on.
func (m Model) typed(room int) string {
	text := []rune(m.edit.input.Value())
	at := min(m.edit.input.Position(), len(text))
	before, after := string(text[:at]), string(text[at:])
	room = max(room-len(caret), 0)

	if console.Width(before)+console.Width(after) > room {
		after = ansi.Truncate(after, max(room/2, room-console.Width(before)), ellipsis)
		before = lastOf(before, room-console.Width(after))
	}

	return m.paint(console.ToneStrong, before) + m.paint(console.ToneAccent, caret) +
		m.paint(console.ToneStrong, after)
}

// lastOf returns text in room columns: all of it, or its end with … before it.
func lastOf(text string, room int) string {
	over := console.Width(text) - room
	if over <= 0 {
		return text
	}

	return ansi.TruncateLeft(text, over+console.Width(ellipsis), ellipsis)
}
