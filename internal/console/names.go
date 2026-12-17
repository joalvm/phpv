package console

import "strings"

// List is a text argument of names, like extensions or paths, that a text
// shows after a colon, with commas between them. A line may break between two
// names, and never inside one.
type List []string

// String returns the names with a comma between them.
func (l List) String() string { return strings.Join(l, ", ") }

// Names is a List that a sentence says: gd, intl and redis.
type Names []string

// In returns the names as a sentence of the language of t says them: with a
// comma between them, and the word for "and" before the last one.
func (n Names) In(t translator) string {
	if len(n) < 2 {
		return List(n).String()
	}

	last := n[len(n)-1]
	and := t.Text("console.and")

	if soundsLikeI(last) {
		and = t.Text("console.and_before_i")
	}

	return List(n[:len(n)-1]).String() + " " + and + " " + last
}

// FirstIn returns the first shown of the names, with commas between them, and that
// there are more of them, or the sentence of In when those are all.
func (n Names) FirstIn(t translator, shown int) string {
	if shown >= len(n) {
		return n.In(t)
	}

	return List(n[:shown]).String() + " " + t.Text("console.and_more")
}

// String returns the names with a comma between them, for a text of no
// language.
func (n Names) String() string { return List(n).String() }

// protectedAll returns names, each one protected as an argument is.
func protectedAll(names []string) []string {
	protected := make([]string, len(names))
	for i, name := range names {
		protected[i] = protect(name)
	}

	return protected
}

// soundsLikeI reports whether name starts with the sound of i, before which
// Spanish writes e in place of y: an i, or an h and an i that is not the
// start of a diphthong, as in hierro.
func soundsLikeI(name string) bool {
	letters := []rune(strings.ToLower(name))
	if len(letters) > 1 && letters[0] == 'h' {
		letters = letters[1:]

		if len(letters) > 1 && strings.ContainsRune("aeiouáéíóú", letters[1]) {
			return false
		}
	}

	return len(letters) > 0 && letters[0] == 'i'
}
