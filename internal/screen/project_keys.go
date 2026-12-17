package screen

import (
	"io"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/picker"
	"github.com/joalvm/phpv/internal/screen/matrix"
)

// projectKeys are the keys of the tab Project.
type projectKeys struct {
	rows  key.Binding
	pages key.Binding
	ends  key.Binding
	mark  key.Binding
	all   key.Binding
	enter key.Binding
	php   key.Binding
	back  key.Binding
}

// newProjectKeys returns the keys that the spec gives the tab.
func newProjectKeys() projectKeys {
	return projectKeys{
		rows:  key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑ ↓", "screen.key_rows")),
		pages: key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup pgdown", "screen.key_pages")),
		ends:  key.NewBinding(key.WithKeys("home", "end"), key.WithHelp("home end", "screen.key_ends")),
		mark:  key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "screen.key_project_mark")),
		all:   key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "screen.key_project_all")),
		enter: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "screen.key_project_enter")),
		php:   key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "screen.key_project_php")),
		back:  key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "screen.key_project_back")),
	}
}

// shownBox returns the box that the tab shows and takes the keys of: the choice
// of PHP while it is open, and the extensions otherwise.
func (p *projectTab) shownBox() *picker.Box {
	if p.choosing {
		return &p.phpBox
	}

	return &p.box
}

// moved returns the tab with the cursor of its box on the row that the key name
// moves it to: a page is the rows in sight but one, and the cursor stops at the
// first and at the last row.
func (p projectTab) moved(name string) projectTab {
	box := p.shownBox()
	page := max(box.Visible()-1, 1)

	steps := map[string]int{"up": -1, "down": 1, "pgup": -page, "pgdown": page, "home": -box.Len(), "end": box.Len()}

	*box = box.Move(steps[name])

	return p
}

// pressInProject applies a key of the tab. The keys that move work while a change
// runs, and the ones that mark, turn on or choose do nothing, since two changes
// never run at once, and nothing before the project is read. While the project is
// read again after a change, Enter and v wait for what it is now.
func (m Model) pressInProject(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	p := m.project
	k := p.keys

	switch {
	case !p.loaded:
		return m, nil
	case p.offering:
		return m.pressInOffer(msg), nil
	case key.Matches(msg, k.rows, k.pages, k.ends):
		m.project = p.moved(msg.String())

		return m, nil
	case m.working(), p.reading && key.Matches(msg, k.enter, k.php):
		return m, nil
	case p.choosing:
		return m.pressInChoice(msg)
	}

	return m.pressInExtensions(msg)
}

// pressInOffer applies a key while the published versions are read for the choice
// of PHP: esc goes back to the extensions, and no other key does anything.
func (m Model) pressInOffer(msg tea.KeyPressMsg) Model {
	if key.Matches(msg, m.project.keys.back) {
		m.project = m.project.withdraw()
	}

	return m
}

// pressInExtensions applies a key to the box of the extensions: the ones that mark
// its rows, Enter, which turns on the marked ones, and v, which opens the choice of
// PHP.
func (m Model) pressInExtensions(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	p := m.project
	k := p.keys

	switch {
	case key.Matches(msg, k.mark):
		m.project.box = p.box.Mark()
	case key.Matches(msg, k.all):
		m.project.box = p.box.MarkAll()
	case key.Matches(msg, k.enter):
		return m.turnOn()
	case key.Matches(msg, k.php):
		return m.offer(false)
	}

	return m, nil
}

// pressInChoice applies a key while the choice of PHP is open: Enter goes on
// with the version of the cursor, and esc goes back to the extensions when there
// is a PHP to go back to.
func (m Model) pressInChoice(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	p := m.project

	switch {
	case key.Matches(msg, p.keys.enter):
		return m.choose()
	case key.Matches(msg, p.keys.back) && p.choice.Leave() != "":
		m.project.choosing = false
	}

	return m, nil
}

// projectHints returns the keys of the tab for the footer, which are the ones
// that its box says: the key that moves when rows are out of sight, the one that
// marks when something can be turned on, Enter with what it does to the rows that
// are marked, when some are, and the one that opens the choice of PHP. In the
// choice, Enter and esc, as the box says them, and esc alone while the published
// versions are read. The keys that have nothing to act on are not there.
func (m Model) projectHints() []matrix.Hint {
	p := m.project

	switch {
	case !p.loaded:
		return nil
	case p.offering:
		return hintsOf(m.text("project.php_leave_back"))
	}

	var hints []matrix.Hint

	if p.shownBox().Scrolls() {
		hints = append(hints, matrix.Hint{Key: "↑↓", Word: m.text("screen.word_move")})
	}

	if p.choosing {
		return append(hints, hintsOf(p.phpBox.Enter(), p.choice.Leave())...)
	}

	if p.report.Pending() > 0 {
		hints = append(hints, matrix.Hint{Key: m.text("screen.name_space"), Word: m.text("screen.word_mark")})
	}

	var enter string
	if len(p.box.Marked()) > 0 {
		enter = p.box.Enter()
	}

	return append(hints, hintsOf(enter, m.panel(m.consoleOn(io.Discard)).ChangeHint())...)
}

// hintsOf returns the hints that texts are, as the box says them: the name of the
// key, a space and the word. A key that does nothing has an empty text, which is
// no hint.
func hintsOf(texts ...string) []matrix.Hint {
	var hints []matrix.Hint

	for _, text := range texts {
		if name, word, _ := strings.Cut(text, " "); name != "" {
			hints = append(hints, matrix.Hint{Key: name, Word: word})
		}
	}

	return hints
}

// projectKeysList returns every key of the tab, for the list that ? opens.
func (m Model) projectKeysList() []matrix.Hint {
	k := m.project.keys
	bindings := []key.Binding{k.rows, k.pages, k.ends, k.mark, k.all, k.enter, k.php, k.back}
	hints := make([]matrix.Hint, 0, len(bindings))

	for _, binding := range bindings {
		help := binding.Help()

		label := help.Key
		if label == "space" {
			label = m.text("screen.name_space")
		}

		hints = append(hints, matrix.Hint{Key: label, Word: m.text(help.Desc)})
	}

	return hints
}
