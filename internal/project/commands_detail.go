package project

import (
	"strings"

	"github.com/joalvm/phpv/internal/console"
)

// detailColumns is how many columns the line below the box has: the box is
// 79 columns wide, and the line starts two columns in.
const detailColumns = 77

// manifestAsker is how composer.json shows among the askers of an extension,
// and the detail line names it as the project's own.
const manifestAsker = "composer.json"

// detail returns the line below the box for an extension: who asks for it,
// as many of them as fit and that there are more when some do not, or, for an
// extension that the layer of the version turns off, the command that makes
// the version follow the global layer again.
func (c commands) detail(row Extension, minor string) string {
	if row.State == OffInVersion {
		return c.texts.Text("project.detail_off", row.Name, row.Name, minor)
	}

	key := c.texts.Plural("project.detail", len(row.RequiredBy))

	for shown := len(row.RequiredBy); ; shown-- {
		text := c.texts.Text(key, row.Name, c.askersList(row.RequiredBy, shown))
		if shown <= 1 || console.Width(text) <= detailColumns {
			return text
		}
	}
}

// askersList names the first shown of the askers of an extension: all of
// them joined with the word of the language for "and", or the first ones and
// that there are more when shown is less than all.
func (c commands) askersList(by []string, shown int) string {
	names := make([]string, 0, shown)

	for _, asker := range by[:shown] {
		if asker == manifestAsker {
			asker = c.texts.Text("project.asker_project")
		}

		names = append(names, asker)
	}

	if shown < len(by) {
		return strings.Join(names, ", ") + " " + c.texts.Text("console.and_more")
	}

	if len(names) == 1 {
		return names[0]
	}

	last := names[len(names)-1]
	and := c.texts.Text("project.list_and")

	if soundsLikeI(last) {
		and = c.texts.Text("project.list_and_before_i")
	}

	return strings.Join(names[:len(names)-1], ", ") + " " + and + " " + last
}

// soundsLikeI reports whether name starts with the sound of i, before which
// Spanish writes e in place of y: an i, or an h and an i that is not the
// start of a diphthong, as in hierro.
func soundsLikeI(name string) bool {
	letters := []rune(strings.ToLower(name))
	if len(letters) == 0 {
		return false
	}

	if letters[0] == 'i' {
		return true
	}

	if letters[0] != 'h' || len(letters) < 2 || letters[1] != 'i' {
		return false
	}

	return len(letters) == 2 || !strings.ContainsRune("aeiouáéíóú", letters[2])
}
