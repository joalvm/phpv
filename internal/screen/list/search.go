package list

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
)

const (
	// searchKey opens the search, and starts its line.
	searchKey = "/"

	// Caret marks where the next character that the user types goes.
	Caret = "_"

	// ellipsis stands for what a text has and its place does not show.
	ellipsis = "…"

	// fewestTyped is the fewest columns of the text of a search beside the count
	// of its rows. With less, the count goes.
	fewestTyped = 12

	// accented lists each letter of the languages of phpv, then the ones that
	// carry it with a mark.
	accented = "aáàâäã eéèêë iíìîï oóòôöõ uúùûü nñ cç"
)

// newInput returns the text of a search. It only keeps the text and the place
// of the caret; the list draws both itself.
func newInput() textinput.Model {
	input := textinput.New()
	input.Prompt = ""
	input.SetVirtualCursor(false)

	return input
}

// Typing reports whether the user is typing the search, so every key is its.
func (l List) Typing() bool {
	return l.typing
}

// Paste adds the text of msg to the search while the user types it, as one
// line: a break between two lines is a space, and the ones at its ends, like the
// one of a line copied whole, are dropped.
func (l List) Paste(msg tea.PasteMsg) List {
	if !l.typing {
		return l
	}

	lines := strings.ReplaceAll(msg.Content, "\r\n", "\n")

	return l.edit(tea.PasteMsg{Content: strings.Trim(lines, "\r\n")})
}

// query returns what the user searches.
func (l List) query() string {
	return l.input.Value()
}

// matches reports whether name holds the text of the search, without regard to
// case or accents. An empty search matches every name, and so does one that only
// delivers its text.
func (l List) matches(name string) bool {
	return l.opts.Delivers || l.query() == "" || strings.Contains(fold(name), fold(l.query()))
}

// fold returns text in lower case and without accents.
func fold(text string) string {
	return strings.Map(plainLetter, strings.ToLower(text))
}

// plainLetter returns r without its accent, or -1 when r is only a mark that
// combines with the letter before it.
func plainLetter(r rune) rune {
	if r <= unicode.MaxASCII {
		return r
	}

	if unicode.Is(unicode.Mn, r) {
		return -1
	}

	for group := range strings.FieldsSeq(accented) {
		letter, size := utf8.DecodeRuneInString(group)
		if strings.ContainsRune(group[size:], r) {
			return letter
		}
	}

	return r
}

// pressSearch applies a key to the search, and reports whether it took it.
func (l List) pressSearch(msg tea.KeyPressMsg) (List, bool) {
	name := msg.String()

	switch {
	case l.opts.Delivers:
		return l.edit(msg), true
	case l.typing && name == "enter":
		return l.keep(), true
	case (l.typing || l.query() != "") && name == "esc":
		return l.clear(), true
	case l.typing:
		return l.edit(msg), true
	case l.opts.Search && name == searchKey:
		return l.open(), true
	}

	return l, false
}

// open starts typing, after the text that is already there.
func (l List) open() List {
	l.typing = true
	l.input.CursorEnd()
	_ = l.input.Focus()

	return l.scrolled()
}

// keep stops typing and keeps the search.
func (l List) keep() List {
	l.typing = false
	l.input.Blur()

	return l.scrolled()
}

// clear stops typing and drops the search, with the cursor on the first row.
func (l List) clear() List {
	searched := l.query() != ""

	l = l.keep()
	l.input.Reset()

	if searched {
		return l.first()
	}

	return l.scrolled()
}

// edit applies a key or a paste to the text. A change of the text sends the
// cursor to the first row that matches.
func (l List) edit(msg tea.Msg) List {
	before := l.query()
	l.input, _ = l.input.Update(msg)

	if l.query() != before {
		return l.first()
	}

	return l
}

// first returns the list with the cursor on its first row.
func (l List) first() List {
	l.top = 0

	return l.moveTo(0)
}

// searchLine returns the line of the search: what opens it, or its text, at
// the left, and at the right the total of the tab, or how many rows match and
// the key that drops the search.
func (l List) searchLine() string {
	room := max(l.width-len(indentation), 0)
	right := l.searchCount()
	left := room - console.Width(right) - len(columnSpace)

	if left < fewestTyped {
		right, left = "", room
	}

	text := l.searchText(left)
	if right == "" {
		return indentation + text
	}

	return indentation + text + strings.Repeat(" ", max(room-console.Width(text)-console.Width(right), 0)) + right
}

// searchText returns the left of the line of the search in room columns: the
// text with its caret while the user types, the text alone once it is kept,
// and what the key opens while there is none.
func (l List) searchText(room int) string {
	room = max(room-len(searchKey+" "), 0)
	mark := l.paint(console.ToneAccent, searchKey) + " "

	switch {
	case l.opts.Delivers && l.atEnd():
		// The caret shows only where the text does not end.
		return mark + l.paint(console.ToneStrong, lastOf(l.query(), room))
	case l.typing:
		before, after := Typed(l.input, room)

		return mark + l.paint(console.ToneStrong, before+Caret+after)
	case l.query() != "" && l.opts.Dimmed:
		return l.paint(console.ToneFaint, searchKey) + " " + ansi.Truncate(l.query(), room, ellipsis)
	case l.query() != "":
		return mark + l.paint(console.ToneStrong, ansi.Truncate(l.query(), room, ellipsis))
	}

	return l.paint(console.ToneFaint, searchKey+" "+ansi.Truncate(l.say("screen.list_search"), room, ellipsis))
}

// atEnd reports whether there is a text and the caret is after all of it.
func (l List) atEnd() bool {
	return l.query() != "" && l.input.Position() >= utf8.RuneCountInString(l.query())
}

// searchCount returns the right of the line of the search.
func (l List) searchCount() string {
	if l.query() == "" || l.opts.Delivers {
		return l.paint(console.ToneFaint, l.content.Total)
	}

	all := 0

	for _, row := range l.content.Rows {
		if row.Empty == "" {
			all++
		}
	}

	return l.paint(console.ToneFaint, l.say("screen.list_found", len(l.found()), all)) + columnSpace +
		l.paint(l.clearTone(), "esc") + " " + l.paint(console.ToneFaint, l.say("screen.list_clear"))
}

// clearTone returns the tone of the key that clears the search.
func (l List) clearTone() console.Tone {
	if l.opts.Dimmed && !l.typing {
		return console.ToneFaint
	}

	return console.ToneStrong
}

// Typed returns the text of input before and after its caret, in room columns
// with one for the caret: a longer text shows the part around the caret, half of
// the room after it at most, with … where it goes on.
func Typed(input textinput.Model, room int) (before, after string) {
	text := []rune(input.Value())
	at := min(input.Position(), len(text))
	before, after = string(text[:at]), string(text[at:])
	room = max(room-len(Caret), 0)

	if console.Width(before)+console.Width(after) > room {
		after = ansi.Truncate(after, max(room/2, room-console.Width(before)), ellipsis)
		before = lastOf(before, room-console.Width(after))
	}

	return before, after
}

// lastOf returns text in room columns: all of it, or its end with … before it.
func lastOf(text string, room int) string {
	over := console.Width(text) - room
	if over <= 0 {
		return text
	}

	return ansi.TruncateLeft(text, over+console.Width(ellipsis), ellipsis)
}
