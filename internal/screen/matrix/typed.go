package matrix

import (
	"charm.land/bubbles/v2/textinput"
	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
)

// caret marks where the next character that the user types goes.
const caret = "_"

// ellipsis stands for what a text has and its place does not show.
const ellipsis = "…"

// typed returns the text of input with the caret where it stands, in room
// columns: a longer text shows the part around the caret, half of the room after
// it at most, with … where it goes on.
func typed(input textinput.Model, room int) string {
	text := []rune(input.Value())
	at := min(input.Position(), len(text))
	before, after := string(text[:at]), string(text[at:])
	room = max(room-len(caret), 0)

	if console.Width(before)+console.Width(after) > room {
		after = clipped(after, max(room/2, room-console.Width(before)))
		before = lastOf(before, room-console.Width(after))
	}

	return before + caret + after
}

// clipped returns text in room columns: all of it, or its start with … after it.
func clipped(text string, room int) string {
	return ansi.Truncate(text, max(room, 0), ellipsis)
}

// lastOf returns text in room columns: all of it, or its end with … before it.
func lastOf(text string, room int) string {
	over := console.Width(text) - room
	if over <= 0 {
		return text
	}

	return ansi.TruncateLeft(text, over+console.Width(ellipsis), ellipsis)
}
