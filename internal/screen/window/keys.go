package window

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
)

// Hint is a key and what it does, as the footer of a window shows them, in the
// user's language.
type Hint struct {
	Key  string
	Word string
}

// Keys are the keys that both windows share. The help of a binding is the label
// drawn at the left of the list that ? opens and the key of its text in
// screen.toml.
type Keys struct {
	Help    key.Binding
	Back    key.Binding
	Quit    key.Binding
	QuitNow key.Binding

	// Scroll moves what does not fit, the list of keys among them.
	Scroll ScrollKeys
}

// NewKeys returns the keys that the spec gives both windows.
func NewKeys() Keys {
	return Keys{
		Help:    key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "screen.key_help")),
		Back:    key.NewBinding(key.WithKeys("esc")),
		Quit:    key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "screen.key_quit")),
		QuitNow: key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "screen.key_quit_now")),
		Scroll:  NewScrollKeys(),
	}
}

// HintsOf returns bindings as the list that ? opens shows them.
func (l Look) HintsOf(bindings ...key.Binding) []Hint {
	hints := make([]Hint, 0, len(bindings))

	for _, binding := range bindings {
		help := binding.Help()
		hints = append(hints, Hint{Key: help.Key, Word: l.Text(help.Desc)})
	}

	return hints
}

// Help is the list of keys that ? opens: whether it is open and how far it is
// scrolled.
type Help struct {
	Open   bool
	scroll Scroll
}

// Opened returns the list open at its top.
func (h Help) Opened() Help {
	return Help{Open: true}
}

// Press applies a key while the list is open: ? and esc close it, the keys
// that scroll move it over total lines, and no other key does anything, so no
// key changes what the list hides.
func (h Help) Press(msg tea.KeyPressMsg, total int) Help {
	keys := NewKeys()

	switch {
	case key.Matches(msg, keys.Help, keys.Back):
		h.Open = false
	case key.Matches(msg, keys.Scroll.Rows, keys.Scroll.Pages, keys.Scroll.Ends):
		h.scroll = h.scroll.Moved(msg.String(), total)
	}

	return h
}

// Fit returns the list in room rows over total lines.
func (h Help) Fit(room, total int) Help {
	h.scroll = h.scroll.Fit(room, total)

	return h
}

// Shown returns the lines of the list that show.
func (h Help) Shown(lines []string) []string {
	return h.scroll.Shown(lines)
}

// Hints returns the keys of the footer while the list is open, over total
// lines: the ones that close it and quit, and before them, when it does not
// fit, the ones that scroll it.
func (h Help) Hints(look Look, total int) []Hint {
	hints := []Hint{{Key: "?", Word: look.Text("screen.word_close")}, {Key: "q", Word: look.Text("screen.word_quit")}}
	if !h.scroll.Hides(total) {
		return hints
	}

	return slices.Insert(hints, 0, Hint{Key: "↑↓", Word: look.Text("screen.word_move")})
}

// HelpLines returns the list of keys: its title, an empty row, and a row for
// each of rows, with its label and what it does. A text that is longer than the
// room it has goes on under itself.
func (l Look) HelpLines(rows []Hint, width int) []string {
	labels := 0

	for _, row := range rows {
		labels = max(labels, console.Width(row.Key))
	}

	room := max(width-len(Indentation)-labels-len(TabGap), 1)
	lines := []string{Indentation + l.Paint(console.ToneStrong, l.Text("screen.help_title")), ""}

	for _, row := range rows {
		label := l.Paint(console.ToneStrong, row.Key) + strings.Repeat(" ", labels-console.Width(row.Key))

		for _, text := range strings.Split(ansi.Wrap(row.Word, room, " "), "\n") {
			lines = append(lines, Indentation+label+TabGap+text)
			label = strings.Repeat(" ", labels)
		}
	}

	return lines
}
