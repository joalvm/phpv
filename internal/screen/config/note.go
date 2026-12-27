package config

import (
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
)

// note returns what the last column says in every version: the versions that
// give something else than the row shows, grouped by what they give, from the
// newest. give returns what a version gives and whether it is something else.
func (m Model) note(give func(version string) (word string, differs bool)) console.Cell {
	var words []string

	versions := map[string][]string{}

	for _, version := range slices.Backward(m.extensions.Versions) {
		word, differs := give(version)
		if !differs {
			continue
		}

		if _, seen := versions[word]; !seen {
			words = append(words, word)
		}

		versions[word] = append(versions[word], version)
	}

	for i, word := range words {
		names := console.Names(versions[word]).In(m.opts.Translator)
		words[i] = m.say("screen.config_in_php", word, names)
	}

	return console.Cell{Text: strings.Join(words, ", "), Tone: console.ToneFaint}
}

// setBy returns who says what the chosen version uses.
func (m Model) setBy(source string) console.Cell {
	switch source {
	case phpini.SettingFromVersion:
		return console.Cell{Text: m.say("screen.config_by_version", m.scope)}
	case phpini.SettingFromGlobal:
		return console.Cell{Text: m.say("screen.config_by_every")}
	}

	return console.Cell{Text: m.say("screen.config_by_php"), Tone: console.ToneFaint}
}
