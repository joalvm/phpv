package config

import "strconv"

// Hint is a key and what it does, as the footer of the screen shows them, in
// the user's language.
type Hint struct {
	Key  string
	Word string
}

// Hints returns the keys of the footer that work now: the ones of the tab, or
// the ones of the value or the search that the user types in, and none while
// the tab has no rows or a save runs.
func (m Model) Hints() []Hint {
	switch {
	case !m.shows() || m.saving:
		return nil
	case m.edit.open:
		return []Hint{m.hint("enter", "screen.word_keep"), m.hint("esc", "screen.word_drop")}
	case m.Typing():
		return []Hint{m.hint("enter", "screen.word_keep"), m.hint("esc", "screen.word_clear")}
	}

	scope := m.hint("←→", "screen.config_word_scope")

	save := m.hint("ctrl+s", "screen.word_save")
	if waiting := m.Pending(); waiting > 0 {
		save.Word += " " + strconv.Itoa(waiting)
	}

	if m.face == Settings {
		return []Hint{m.hint("enter", "screen.word_edit"), m.hint("delete", "screen.config_word_delete"), save, scope}
	}

	return []Hint{m.hint(m.say("screen.name_space"), "screen.word_mark"), scope, save}
}

// Keys returns every key of both tabs, for the list that ? opens: first the
// four that move, and then the ones that change or search.
func (m Model) Keys() []Hint {
	return []Hint{
		m.hint("↑ ↓", "screen.key_rows"),
		m.hint("pgup pgdown", "screen.key_pages"),
		m.hint("home end", "screen.key_ends"),
		m.hint("← →", "screen.key_columns"),
		m.hint(m.say("screen.name_space"), "screen.key_space"),
		m.hint("enter", "screen.key_enter"),
		m.hint("delete", "screen.key_delete"),
		m.hint("/", "screen.key_search"),
		m.hint("ctrl+s", "screen.key_apply"),
		m.hint("esc", "screen.key_esc"),
	}
}

// hint returns the hint of key with the word of the text of word.
func (m Model) hint(key, word string) Hint {
	return Hint{Key: key, Word: m.say(word)}
}
