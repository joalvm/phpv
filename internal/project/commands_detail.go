package project

import (
	"strings"

	"github.com/joalvm/phpv/internal/console"
)

// manifestAsker is how composer.json shows among the askers of an extension,
// and the line under its row names it as the project's own.
const manifestAsker = "composer.json"

// AskerNames returns the askers of an extension as a sentence says them: the
// project itself, which Extension.RequiredBy lists as composer.json and before
// any other, is own, like "your composer.json", and a package keeps its name.
func AskerNames(own string, by []string) []string {
	names := make([]string, len(by))

	for i, asker := range by {
		names[i] = asker
		if asker == manifestAsker {
			names[i] = own
		}
	}

	return names
}

// askers returns who asks for an extension: the first, and how many more.
func (c commands) askers(by []string) string {
	if len(by) <= 1 {
		return strings.Join(by, "")
	}

	return c.texts.Text("project.asked_more", by[0], len(by)-1)
}

// askersList names the first shown of the askers of an extension: all of
// them joined with the word of the language for "and", or the first ones and
// that there are more when shown is less than all.
func (c commands) askersList(by []string, shown int) string {
	return console.Names(AskerNames(c.texts.Text("project.asker_project"), by)).FirstIn(c.texts, shown)
}
