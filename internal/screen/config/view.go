package config

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
)

const (
	// indentation is the space at the left of every line of the screen.
	indentation = "  "

	ellipsis = "…"
)

// View returns the lines of the tab, as many as its height, and one more for
// the second line of the text of a row: the scope, but for a project, over the
// search, the names of the columns and the rows, and under them what runs while
// a save does. Without a version there is only what to do, and after a failed
// read with nothing to show there is no line: the screen says the failure in
// place.
func (m Model) View() []string {
	switch {
	case m.err != nil:
		return nil
	case !m.loaded:
		return m.fitted([]string{indentation + m.spinner.View() + " " + m.say("screen.loading")})
	case len(m.extensions.Versions) == 0:
		return m.fitted([]string{indentation + m.paint(console.ToneFaint, m.say("screen.config_no_versions"))})
	}

	rows := m.lists[m.face].View()
	if m.edit.open {
		rows = m.withEditor(rows)
	}

	lines := rows
	if m.opts.Project == nil {
		lines = append([]string{m.scopeLine()}, rows...)
	}

	if m.saving {
		lines = append(lines, "", indentation+m.spinner.View()+" "+m.say("screen.applying"))
	}

	return m.fitted(lines)
}

// fitted returns lines cut to the size of the tab.
func (m Model) fitted(lines []string) []string {
	for i, line := range lines {
		lines[i] = ansi.Truncate(strings.TrimRight(line, " "), max(m.width, 0), ellipsis)
	}

	return lines[:min(len(lines), max(m.height+1, 0))]
}

// say returns the text of key in the language of the screen.
func (m Model) say(key string, args ...any) string {
	return m.opts.Translator.Text(key, args...)
}

// count returns the text of name that counts n.
func (m Model) count(name string, n int) string {
	return m.say(m.opts.Translator.Plural(name, n), n)
}

// paint returns text in tone, or as it is without color.
func (m Model) paint(tone console.Tone, text string) string {
	if !m.opts.Color {
		return text
	}

	return console.Paint(tone, text)
}
