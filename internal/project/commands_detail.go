package project

import "github.com/joalvm/phpv/internal/console"

// manifestAsker is how composer.json shows among the askers of an extension,
// and the detail line names it as the project's own.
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

// detail returns the line below the box for an extension, which has room for
// columns: who asks for it, as many of them as fit and that there are more when
// some do not, or, for an extension that the layer of the version turns off, the
// command that makes the version follow the global layer again.
func (c commands) detail(row Extension, minor string, columns int) string {
	if row.State == OffInVersion {
		return c.texts.Text("project.detail_off", row.Name, row.Name, minor)
	}

	key := c.texts.Plural("project.detail", len(row.RequiredBy))

	for shown := len(row.RequiredBy); ; shown-- {
		text := c.texts.Text(key, row.Name, c.askersList(row.RequiredBy, shown))
		if shown <= 1 || console.Width(text) <= columns {
			return text
		}
	}
}

// askersList names the first shown of the askers of an extension: all of
// them joined with the word of the language for "and", or the first ones and
// that there are more when shown is less than all.
func (c commands) askersList(by []string, shown int) string {
	return console.Names(AskerNames(c.texts.Text("project.asker_project"), by)).FirstIn(c.texts, shown)
}
