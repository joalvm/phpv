package screen

import (
	"context"
	"errors"
	"io"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/picker"
	"github.com/joalvm/phpv/internal/project"
	"github.com/joalvm/phpv/internal/screen/matrix"
)

// projectMsg is what a read of the project returns: what it found or the error
// that stopped it, and the number of the read that made it.
type projectMsg struct {
	read   int
	report project.Report
	err    error
}

// offerMsg is what the offer of the choice of PHP returns: the choice and
// whether there is one to make, what the offer said while it ran, and the error
// that stopped it.
type offerMsg struct {
	read    int
	choice  project.Choice
	offered bool
	printed []string
	err     error
}

// projectTab is the state of the tab Project: it reads the project behind a
// spinner the first time it opens, and again after a change, keeping what it had
// meanwhile.
type projectTab struct {
	keys    projectKeys
	spinner spinner.Model

	// read numbers the reads and the offers, so the result of one that was left
	// behind is not taken for the one that runs.
	read int

	// started is true once a read has started, and reading while one runs.
	started, reading bool

	// stale is true when a change touched what the tab shows after the last read
	// started.
	stale bool

	// offering is true while the published versions are read to offer the choice
	// of PHP, and cancel ends the read or the offer that runs.
	offering bool
	cancel   context.CancelFunc

	// report is what the last read found, and loaded is true while there is one:
	// a read that fails leaves err and takes it away. head is the lines of the
	// project under the tabs.
	report project.Report
	loaded bool
	err    error
	head   []string

	// box holds the extensions that the project asks for, with the cursor and the
	// marks of the user. choice and phpBox are the choice of PHP, which takes the
	// place of the box while choosing is true.
	box      picker.Box
	choice   project.Choice
	phpBox   picker.Box
	choosing bool

	// opened is true once a read found the project, and the choice of PHP opens
	// by itself only at the first one.
	opened bool

	// job is the change that this tab started, so its rows show it and no other.
	job *job
}

// newProjectTab returns the state of a tab that has read nothing.
func newProjectTab() projectTab {
	return projectTab{keys: newProjectKeys(), spinner: spinner.New()}
}

// due reports whether the tab has to read: it has not, or a change touched what
// it shows since it did, and nothing runs.
func (p projectTab) due() bool {
	return !p.reading && !p.offering && (!p.started || p.stale)
}

// abandon drops the read or the offer that runs, if one does, closes the choice
// of PHP, whose versions the change may have touched, and leaves the tab due for
// another read.
func (p projectTab) abandon() projectTab {
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}

	p.reading, p.offering, p.choosing = false, false, false
	p.stale = true

	return p
}

// withdraw drops the offer of the choice of PHP while the published versions are
// read, and goes back to the extensions.
func (p projectTab) withdraw() projectTab {
	p.cancel()
	p.cancel, p.offering = nil, false

	return p
}

// waiting reports whether the tab has nothing to show but the spinner: the first
// read runs, or the published versions are read to offer the choice of PHP.
func (p projectTab) waiting() bool {
	return (p.reading && !p.loaded && p.err == nil) || p.offering
}

// startProject starts a read when the tab is open and due, in the background:
// the spinner turns, and what it finds comes back as a message. A read that the
// user leaves for another tab goes on, so the tab shows the project when the
// user comes back.
func (m Model) startProject() (Model, tea.Cmd) {
	p := m.project
	if m.tab != Project || !p.due() {
		return m, nil
	}

	ctx, cancel := context.WithCancel(m.ctx)

	p.read++
	p.started, p.reading, p.stale = true, true, false
	p.cancel = cancel
	m.project = p

	return m, tea.Batch(p.spinner.Tick, m.readProject(ctx, p.read))
}

// readProject reads the project of the folder that phpv runs in. A machine with
// no PHP is no error: the tab then offers the choice of one.
func (m Model) readProject(ctx context.Context, read int) tea.Cmd {
	return func() tea.Msg {
		report, err := m.opts.Project.Inspect(ctx, project.Request{Dir: m.opts.Dir, AllowNone: true})

		return projectMsg{read: read, report: report, err: err}
	}
}

// projected takes what a read found, unless the read was left behind. The box
// keeps the cursor and the marks of the user while the PHP is the same one, and
// the first time that a read finds a PHP that does not meet the project, the
// choice of PHP opens by itself, as phpv sync does.
func (m Model) projected(msg projectMsg) (Model, tea.Cmd) {
	p := m.project
	if !p.reading || msg.read != p.read {
		return m, nil
	}

	p.cancel()
	p.cancel, p.reading = nil, false

	if msg.err != nil {
		p.err, p.loaded = msg.err, false
		m.project = p

		return m, nil
	}

	var left project.Left
	if p.loaded && p.report.PHP.Minor == msg.report.PHP.Minor {
		left = p.report.Left(p.box)
	}

	first := !p.opened
	report := msg.report.Placed(left)

	p.report, p.loaded, p.err, p.opened = report, true, nil, true
	p.box = m.panel(m.consoleOn(io.Discard)).Extensions(report, m.opts.Color, left)
	m.project = p

	if first && msg.report.NeedsAnotherPHP() {
		return m.offer(true)
	}

	return m, nil
}

// consoleOn returns a console as wide as the terminal that prints on out, as the
// commands print on their own.
func (m Model) consoleOn(out io.Writer) *console.Console {
	width := func() int { return m.width }

	return console.New(console.Options{
		Stdout:      out,
		Stderr:      io.Discard,
		Translator:  m.opts.Translator,
		Color:       m.opts.Color,
		StderrColor: m.opts.Color,
		Width:       width,
		StderrWidth: width,
	})
}

// panel returns what the tab takes from phpv sync, for a command that prints on
// out.
func (m Model) panel(out *console.Console) project.Panel {
	return project.NewPanel(m.opts.Translator, out, m.opts.Project, m.changer(out), m.opts.Dir)
}

// offer starts the read of the published versions that the choice of PHP lists.
// byItself says that the choice opens because the PHP does not meet the project,
// and not because the user asked for it.
func (m Model) offer(byItself bool) (Model, tea.Cmd) {
	p := m.project
	report := p.report
	ctx, cancel := context.WithCancel(m.ctx)

	p.read++
	p.offering = true
	p.cancel = cancel
	m.project = p

	read := p.read

	return m, tea.Batch(p.spinner.Tick, func() tea.Msg {
		out := m.consoleOn(io.Discard)
		choice, offered, err := m.panel(out).Offer(ctx, report, byItself)

		return offerMsg{read: read, choice: choice, offered: offered, printed: out.Closing(), err: err}
	})
}

// offered takes the choice of PHP, unless the offer was left behind. What the
// offer said goes above the footer, as the command says it, and so does the error
// that stopped it.
func (m Model) offered(msg offerMsg) Model {
	p := m.project
	if !p.offering || msg.read != p.read {
		return m
	}

	p.cancel()
	p.cancel, p.offering = nil, false

	switch {
	case errors.Is(msg.err, context.Canceled):
	case msg.err != nil:
		m = m.tell(&notice{say: matrix.NoticeMsg{Err: msg.err}})
	case len(msg.printed) > 0:
		m = m.tell(&notice{printed: msg.printed})
	}

	if msg.offered {
		p.choice, p.choosing = msg.choice, true
		p.phpBox = m.choiceBox(msg.choice)
	}

	m.project = p

	return m
}

// tickProject turns the spinner of the tab while it has nothing else to show.
func (m Model) tickProject(msg spinner.TickMsg) (Model, tea.Cmd) {
	if !m.project.waiting() {
		return m, nil
	}

	var cmd tea.Cmd

	m.project.spinner, cmd = m.project.spinner.Update(msg)

	return m, cmd
}
