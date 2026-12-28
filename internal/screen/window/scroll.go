package window

import "charm.land/bubbles/v2/key"

// ScrollKeys are the keys that scroll rows that do not fit their room.
type ScrollKeys struct {
	Rows  key.Binding
	Pages key.Binding
	Ends  key.Binding
}

// NewScrollKeys returns the keys that the spec gives to scroll.
func NewScrollKeys() ScrollKeys {
	return ScrollKeys{
		Rows:  key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑ ↓", "screen.key_rows")),
		Pages: key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup pgdown", "screen.key_pages")),
		Ends:  key.NewBinding(key.WithKeys("home", "end"), key.WithHelp("home end", "screen.key_ends")),
	}
}

// Scroll is how far rows that do not fit their room are scrolled: top is the
// row that shows first, of room rows that show.
type Scroll struct{ top, room int }

// Moved returns s after the key name over total rows, never before the first
// row and never so far down that rows go missing.
func (s Scroll) Moved(name string, total int) Scroll {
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

// Fit returns s in room rows over total, scrolled back when more rows fit than
// it shows from its top.
func (s Scroll) Fit(room, total int) Scroll {
	s.room = room
	s.top = min(s.top, max(total-room, 0))

	return s
}

// Shown returns the rows of lines that show.
func (s Scroll) Shown(lines []string) []string {
	return lines[s.top:min(s.top+s.room, len(lines))]
}

// Hides reports whether rows of total are out of sight.
func (s Scroll) Hides(total int) bool {
	return total > s.room
}
