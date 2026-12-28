package config

import (
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/console"
)

// scopeGap separates the parts of the line of the scope.
const scopeGap = "   "

// scopeIndex returns the place of the scope among its choices: 0 for every
// version, and then each installed one, from the oldest.
func (m Model) scopeIndex() int {
	return slices.Index(m.extensions.Versions, m.scope) + 1
}

// choose moves the scope by step among its choices, without going around. The
// one of a project never moves.
func (m Model) choose(step int) Model {
	if m.opts.Project != nil {
		return m
	}

	at := min(max(m.scopeIndex()+step, 0), len(m.extensions.Versions))

	m.scope = ""
	if at > 0 {
		m.scope = m.extensions.Versions[at-1]
	}

	return m.refresh()
}

// scopeLine returns the line of the scope: its name and each choice, with the
// mark of the chosen one. When they do not fit, it shows the chosen one, whole,
// and the ones around it that fit, with … on a side that goes on.
func (m Model) scopeLine() string {
	names := append([]string{m.say("screen.config_all_versions")}, m.extensions.Versions...)
	chosen := m.scopeIndex()

	// The chosen one takes, at most, itself and … on both sides.
	alone := choiceWidth(names[chosen]) + 2*(console.Width(ellipsis)+len(scopeGap))

	label := m.say("screen.config_scope")
	lead := indentation + m.paint(console.ToneFaint, label) + scopeGap
	room := m.width - console.Width(indentation+label+scopeGap)

	if alone > room {
		lead, room = indentation, m.width-len(indentation)
	}

	if alone > room {
		return lead + m.chosenChoice(names[chosen])
	}

	first, last := around(names, chosen, room)

	var parts []string

	if first > 0 {
		parts = append(parts, m.paint(console.ToneFaint, ellipsis))
	}

	for i := first; i <= last; i++ {
		if i == chosen {
			parts = append(parts, m.chosenChoice(names[i]))
		} else {
			parts = append(parts, m.otherChoice(names[i]))
		}
	}

	if last < len(names)-1 {
		parts = append(parts, m.paint(console.ToneFaint, ellipsis))
	}

	return lead + strings.Join(parts, scopeGap)
}

// around returns the first and the last of the names around chosen that fit
// in room, one more on each side in turn.
func around(names []string, chosen, room int) (first, last int) {
	first, last = chosen, chosen

	for grew := true; grew; {
		grew = false

		if last < len(names)-1 && aroundWidth(names, first, last+1) <= room {
			last, grew = last+1, true
		}

		if first > 0 && aroundWidth(names, first-1, last) <= room {
			first, grew = first-1, true
		}
	}

	return first, last
}

// aroundWidth returns the width of the choices from first to last, with the …
// of each side that goes on.
func aroundWidth(names []string, first, last int) int {
	width := -len(scopeGap)

	for _, name := range names[first : last+1] {
		width += len(scopeGap) + choiceWidth(name)
	}

	for _, goesOn := range []bool{first > 0, last < len(names)-1} {
		if goesOn {
			width += len(scopeGap) + console.Width(ellipsis)
		}
	}

	return width
}

// choiceWidth returns the width of a choice with its mark.
func choiceWidth(name string) int {
	return console.Width("○ " + name)
}

// chosenChoice returns the chosen choice of the scope with its mark.
func (m Model) chosenChoice(name string) string {
	return m.paint(console.ToneAccent, "●") + " " + m.paint(console.ToneStrong, name)
}

// otherChoice returns a choice of the scope that is not chosen.
func (m Model) otherChoice(name string) string {
	return m.paint(console.ToneFaint, "○") + " " + m.paint(console.ToneFaint, name)
}
