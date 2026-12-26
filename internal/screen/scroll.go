package screen

import "charm.land/bubbles/v2/key"

// scrollKeys are the keys that scroll rows that do not fit their room.
type scrollKeys struct {
	rows  key.Binding
	pages key.Binding
	ends  key.Binding
}

// newScrollKeys returns the keys that the spec gives to scroll.
func newScrollKeys() scrollKeys {
	return scrollKeys{
		rows:  key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑ ↓", "screen.key_rows")),
		pages: key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup pgdown", "screen.key_pages")),
		ends:  key.NewBinding(key.WithKeys("home", "end"), key.WithHelp("home end", "screen.key_ends")),
	}
}

// scroll is how far rows that do not fit their room are scrolled, which
// Diagnosis and the list of keys share: top is the row that shows first, of
// room rows that show.
type scroll struct{ top, room int }

// moved returns s after the key name over total rows, never before the first
// row and never so far down that rows go missing.
func (s scroll) moved(name string, total int) scroll {
	page := max(s.room-1, 1)
	last := max(total-s.room, 0)

	top := s.top

	switch name {
	case "up":
		top--
	case "down":
		top++
	case "pgup":
		top -= page
	case "pgdown":
		top += page
	case "home":
		top = 0
	case "end":
		top = last
	}

	s.top = min(max(top, 0), last)

	return s
}

// fit returns s in room rows over total, scrolled back when more rows fit than
// it shows from its top.
func (s scroll) fit(room, total int) scroll {
	s.room = room
	s.top = min(s.top, max(total-room, 0))

	return s
}

// shown returns the rows of lines that show.
func (s scroll) shown(lines []string) []string {
	return lines[s.top:min(s.top+s.room, len(lines))]
}

// hides reports whether rows of total are out of sight.
func (s scroll) hides(total int) bool {
	return total > s.room
}
