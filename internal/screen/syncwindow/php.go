package syncwindow

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/project"
	"github.com/joalvm/phpv/internal/screen/window"
	"github.com/joalvm/phpv/internal/versions"
)

// phpBox is the box of PHP, which takes the place of the tabs and the list
// while it is open.
type phpBox struct {
	// open says that the box shows, and byItself that it opened because the
	// PHP of the machine does not meet the project or there is none.
	open, byItself bool

	// releases are the published versions, once read says that they were, or
	// unread why they could not be. reading says that they are asked for.
	releases      []versions.Release
	read, reading bool
	unread        error

	// spinner turns while the releases are read.
	spinner spinner.Model

	// choices are the rows of the box, and cursor the one that Enter takes.
	choices project.PHPBox
	cursor  int

	// work is the change of PHP that runs, to the version of changing, and
	// after what the project says once it ends.
	work     window.Work
	changing project.PHPChoice
	after    *reread
}

// releasesMsg is what reading the published versions found.
type releasesMsg struct {
	releases []versions.Release
	err      error
}

// openBox opens the box of PHP, which reads the published versions the first
// time that it opens.
func (m Model) openBox(byItself bool) (Model, tea.Cmd) {
	m.box.open, m.box.byItself = true, byItself
	if m.box.read {
		return m.listed()
	}

	m.box.reading, m.box.unread, m.box.spinner = true, nil, spinner.New()

	return m, tea.Batch(m.readReleases(), m.box.spinner.Tick)
}

// readReleases reads what downloads.php.net publishes.
func (m Model) readReleases() tea.Cmd {
	ctx, opts := m.ctx, m.opts

	return func() tea.Msg {
		service := func() (*versions.Service, error) { return opts.Versions, nil }
		releases, err := versions.NewChanger(opts.Translator, nil, service, opts.Errors).Releases(ctx)

		return releasesMsg{releases: releases, err: err}
	}
}

// released takes what was read of the published versions.
func (m Model) released(msg releasesMsg) (Model, tea.Cmd) {
	m.box.reading = false
	m.box.releases, m.box.unread, m.box.read = msg.releases, msg.err, msg.err == nil

	if !m.box.open {
		return m, nil
	}

	return m.listed()
}

// listed lists the versions in the box, with the cursor where it starts. With
// none to list, neither installed nor published, the window ends with the error
// that says it.
func (m Model) listed() (Model, tea.Cmd) {
	box, err := m.opts.Projects.PHPBox(m.opts.Translator, m.report, m.box.releases, m.box.byItself)
	if err != nil {
		m.strip = m.strip.Tell(&window.Notice{Say: window.NoticeMsg{Err: err}})

		return m.closeBox()
	}

	if len(box.Choices) == 0 {
		m.failed = &phpini.NoVersionsError{}

		return m, tea.Quit
	}

	m.box.choices, m.box.cursor = box, box.Cursor

	return m, nil
}

// closeBox shows the tabs again, and tells what the project does not get and
// no row says, and the php.ini that are behind, which wait while the box is
// open.
func (m Model) closeBox() (Model, tea.Cmd) {
	m.box.open = false
	m = m.warned()

	var stale tea.Cmd

	m.config, stale = m.config.Warn()

	return m, stale
}

// leaveBox does what esc does in the box: it goes back to the tabs, and ends
// the window when no PHP is active.
func (m Model) leaveBox() (Model, tea.Cmd) {
	if m.box.byItself && m.report.PHP.Minor == "" {
		return m, tea.Quit
	}

	return m.closeBox()
}

// pressInBox applies a key while the box is open. While a change runs only the
// list of keys and q work.
func (m Model) pressInBox(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Help):
		m.help = m.help.Opened()

		return m, nil
	case key.Matches(msg, m.keys.Quit):
		return m.quit()
	case m.box.work.Running():
		return m, nil
	case key.Matches(msg, m.keys.Back):
		return m.leaveBox()
	case m.box.reading:
		return m, nil
	case key.Matches(msg, m.keys.enter):
		return m.choose()
	}

	m.box.cursor = m.moved(msg)

	return m, nil
}

// moved returns where the cursor of the box goes with msg.
func (m Model) moved(msg tea.KeyPressMsg) int {
	rows := len(m.box.choices.Choices)
	page := max(m.shownRows()-1, 1)
	steps := map[string]int{"up": -1, "down": 1, "pgup": -page, "pgdown": page, "home": -rows, "end": rows}

	scroll := m.keys.Scroll
	if !key.Matches(msg, scroll.Rows, scroll.Pages, scroll.Ends) {
		return m.box.cursor
	}

	return min(max(m.box.cursor+steps[msg.String()], 0), max(rows-1, 0))
}

// chosen returns the choice of the cursor of the box, and false while the box
// has none.
func (m Model) chosen() (project.PHPChoice, bool) {
	if m.box.reading || m.box.cursor >= len(m.box.choices.Choices) {
		return project.PHPChoice{}, false
	}

	return m.box.choices.Choices[m.box.cursor], true
}

// boxHints returns the keys of the footer while the box is open.
func (m Model) boxHints() []window.Hint {
	var hints []window.Hint

	if choice, found := m.chosen(); found {
		hints = append(hints, hintOf(m.text(choice.Enter.Key, choice.Enter.Args...)))
	}

	switch {
	case !m.box.byItself:
		hints = append(hints, hintOf(m.text("project.php_leave_back")))
	case m.report.PHP.Minor != "":
		hints = append(hints, hintOf(m.text("project.php_leave_stay", m.report.PHP.Minor)))
	default:
		hints = append(hints, hintOf(m.text("project.php_leave_quit")))
	}

	return append(hints,
		window.Hint{Key: "?", Word: m.text("screen.word_help")},
		window.Hint{Key: "q", Word: m.text("screen.word_quit")},
	)
}

// boxKeys returns the list of the keys of the box.
func (m Model) boxKeys() []window.Hint {
	scroll := m.keys.Scroll
	moving := m.look().HintsOf(scroll.Rows, scroll.Pages, scroll.Ends)

	return slices.Concat(
		m.look().WithMouse(moving, len(moving)),
		m.look().HintsOf(m.keys.enter),
		[]window.Hint{{Key: "esc", Word: m.text("screen.sync_key_box_esc")}},
		m.look().HintsOf(m.keys.Help, m.keys.Quit, m.keys.QuitNow),
	)
}

// hintOf returns the hint of a text that starts with its key, like "esc back".
func hintOf(text string) window.Hint {
	name, word, _ := strings.Cut(text, " ")

	return window.Hint{Key: name, Word: word}
}
