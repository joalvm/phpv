package screen

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/phpini"
)

// extensionDirective is the directive that phpv sets itself: no layer can
// hold it, as phpini says.
const extensionDirective = "extension_dir"

// editor is the text input that opens over a cell of Settings: whether it
// is open, the cell it edits and the row of that cell.
type editor struct {
	input textinput.Model
	open  bool
	key   cellKey
	row   phpini.SettingRow
}

// newEditor returns a closed editor. The text input only keeps the text
// and the place of the caret; the screen draws both itself.
func newEditor() editor {
	input := textinput.New()
	input.Prompt = ""
	input.SetVirtualCursor(false)

	return editor{input: input}
}

// begin opens the editor over the cell of row in layer, with value in it
// and the caret at its end.
func (e editor) begin(row phpini.SettingRow, layer, value string) editor {
	e.open, e.row = true, row
	e.key = cellKey{tab: tabSettings, layer: layer, name: row.Directive}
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

// view returns the text of the editor with a caret where it stands.
func (e editor) view() string {
	text := []rune(e.input.Value())
	at := min(e.input.Position(), len(text))

	return string(text[:at]) + "_" + string(text[at:])
}

// status is a line that the footer shows under the keys, until the next
// key: why something was refused, or what came of an action.
type status struct {
	text string
	tone tone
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

// editCell opens the editor over the cell under the cursor with the value that
// the cell shows, which is empty for a cell that inherits.
func (m model) editCell() model {
	row, layer, found := m.target()
	if !found {
		return m
	}

	value := ""
	if shown := m.shownValue(row, layer); shown != nil {
		value = *shown
	}

	m.edit = m.edit.begin(row, layer, value)

	return m
}

// edited applies a key while the editor is open: enter keeps the value, esc
// drops the edit, and every other key edits the text.
func (m model) edited(msg tea.KeyPressMsg) model {
	switch msg.String() {
	case "enter":
		return m.keepEdit()
	case "esc":
		m.edit = m.edit.end()
	default:
		m.edit.input, _ = m.edit.input.Update(msg)
	}

	return m
}

// keepEdit makes the text of the editor a pending change of its cell. A
// value that breaks a rule stays in the editor, with the reason in the
// footer, and a directive that no installed PHP knows is kept with a
// notice.
func (m model) keepEdit() model {
	key := m.edit.key
	value := m.edit.input.Value()

	if reason := refusal(key.name, value); reason != "" {
		m.status = status{text: m.text(reason), tone: toneBad}

		return m
	}

	row := m.edit.row
	m = m.setValue(row, key.layer, &value)
	m.edit = m.edit.end()

	if _, kept := m.pending[key]; kept && !row.Known && len(m.settings.Versions) > 0 {
		m.status = status{text: m.text("screen.notice_directive_unknown", key.name), tone: toneWarning}
	}

	return m
}

// pasted applies a paste: into the editor while it is open, which refuses a
// text with a line break, and into the filter while it is typed.
func (m model) pasted(msg tea.PasteMsg) model {
	if m.applying {
		return m
	}

	m.status = status{}

	switch {
	case m.edit.open && strings.ContainsAny(msg.Content, "\r\n"):
		m.status = status{text: m.text("screen.edit_line_break"), tone: toneBad}
	case m.edit.open:
		m.edit.input, _ = m.edit.input.Update(msg)
	case m.position().search.typing:
		m = m.typeInto(msg)
	}

	return m
}
