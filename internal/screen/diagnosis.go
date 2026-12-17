package screen

import (
	"context"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/doctor"
	"github.com/joalvm/phpv/internal/screen/matrix"
)

// Doctor checks the machine that the tab of diagnosis shows.
type Doctor interface {
	// Run runs every check and returns what they found. It stops when ctx
	// ends.
	Run(ctx context.Context) doctor.Report
}

// reportMsg is what a read of the doctor returns: its report, and the number
// of the read that made it.
type reportMsg struct {
	read   int
	report doctor.Report
}

// diagnosisKeys are the keys of the tab of diagnosis.
type diagnosisKeys struct {
	rows  key.Binding
	pages key.Binding
	ends  key.Binding
	check key.Binding
}

// newDiagnosisKeys returns the keys that the spec gives the tab.
func newDiagnosisKeys() diagnosisKeys {
	return diagnosisKeys{
		rows:  key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑ ↓", "screen.key_rows")),
		pages: key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup pgdown", "screen.key_pages")),
		ends:  key.NewBinding(key.WithKeys("home", "end"), key.WithHelp("home end", "screen.key_ends")),
		check: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "screen.key_check")),
	}
}

// diagnosis is the state of the tab of diagnosis: the doctor reads in the
// background, so the screen is never held, and the tab shows the spinner
// until its report comes.
type diagnosis struct {
	keys    diagnosisKeys
	spinner spinner.Model

	// read numbers the reads, so the report of a read that was left behind
	// is not taken for the one that runs.
	read int

	// started is true once a read has started, and reading while one runs.
	started, reading bool

	// stale is true when the screen changed something after the last read
	// started, or when the user asked for another read.
	stale bool

	// cancel ends the read that runs.
	cancel context.CancelFunc

	// report is what the last read found, and lines the report as it shows
	// in width columns, of which room show from the row top on.
	report    doctor.Report
	lines     []string
	width     int
	top, room int
}

// newDiagnosis returns the state of a tab that has read nothing.
func newDiagnosis() diagnosis {
	return diagnosis{keys: newDiagnosisKeys(), spinner: spinner.New()}
}

// due reports whether the tab has to read: it has not, or something changed
// since it did, and no read runs.
func (d diagnosis) due() bool {
	return !d.reading && (!d.started || d.stale)
}

// abandon drops the read that runs, if one does, and leaves the tab due for
// another.
func (d diagnosis) abandon() diagnosis {
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}

	d.reading = false
	d.stale = true

	return d
}

// scrolled returns the row that the report shows first after the key name, which
// is never before the first row and never so far down that rows go missing.
func (d diagnosis) scrolled(name string) int {
	page := max(d.room-1, 1)
	last := max(len(d.lines)-d.room, 0)

	var top int

	switch name {
	case "up":
		top = d.top - 1
	case "down":
		top = d.top + 1
	case "pgup":
		top = d.top - page
	case "pgdown":
		top = d.top + page
	case "home":
		top = 0
	case "end":
		top = last
	default:
		top = d.top
	}

	return min(max(top, 0), last)
}

// startRead starts a read when the tab is open and due, in the background:
// the spinner turns, and the report comes back as a message. A read that
// the user leaves for another tab goes on, so the tab shows its report when
// the user comes back.
func (m Model) startRead() (Model, tea.Cmd) {
	d := m.diagnosis
	if m.tab != Diagnosis || !d.due() {
		return m, nil
	}

	ctx, cancel := context.WithCancel(m.ctx)

	d.read++
	d.started, d.reading, d.stale = true, true, false
	d.cancel = cancel
	d.lines, d.top = nil, 0
	m.diagnosis = d

	return m, tea.Batch(d.spinner.Tick, m.check(ctx, d.read))
}

// check runs the doctor.
func (m Model) check(ctx context.Context, read int) tea.Cmd {
	return func() tea.Msg {
		return reportMsg{read: read, report: m.opts.Doctor.Run(ctx)}
	}
}

// reported takes the report of a read, unless the read was left behind.
func (m Model) reported(msg reportMsg) Model {
	d := m.diagnosis
	if !d.reading || msg.read != d.read {
		return m
	}

	d.cancel()
	d.cancel, d.reading, d.report = nil, false, msg.report
	d.width = 0
	m.diagnosis = d

	return m
}

// fitDiagnosis gives the tab the room that the frame leaves it, and draws
// the report again when its width is another one.
func (m Model) fitDiagnosis(width, room int) Model {
	d := m.diagnosis
	if d.started && !d.reading && d.width != width {
		d.lines, d.width = m.reportLines(d.report, width), width
	}

	d.room = room
	d.top = min(d.top, max(len(d.lines)-room, 0))
	m.diagnosis = d

	return m
}

// reportLines returns report as the tab shows it in width columns. The first
// block of a console starts with an empty line, which the tab leaves out: its
// rows start under the tabs.
func (m Model) reportLines(report doctor.Report, width int) []string {
	lines := m.printed(func(c *console.Console) error {
		return doctor.Screen(c, m.opts.Translator, m.opts.Errors, report)
	})

	if len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}

	return m.fitted(lines, width)
}

// diagnosisBody returns the rows of the report that fit the room, or the
// spinner while a read runs.
func (m Model) diagnosisBody() []string {
	d := m.diagnosis
	if d.reading {
		return []string{indentation + d.spinner.View() + " " + m.text("screen.checking")}
	}

	return d.lines[d.top:min(d.top+d.room, len(d.lines))]
}

// pressInDiagnosis applies a key of the tab: r reads again, and the others
// scroll the report.
func (m Model) pressInDiagnosis(msg tea.KeyPressMsg) Model {
	d := m.diagnosis

	switch {
	case key.Matches(msg, d.keys.check):
		d = d.abandon()
	case key.Matches(msg, d.keys.rows, d.keys.pages, d.keys.ends):
		d.top = d.scrolled(msg.String())
	}

	m.diagnosis = d

	return m
}

// tickDiagnosis turns the spinner of the tab while a read runs.
func (m Model) tickDiagnosis(msg spinner.TickMsg) (Model, tea.Cmd) {
	if !m.diagnosis.reading {
		return m, nil
	}

	var cmd tea.Cmd

	m.diagnosis.spinner, cmd = m.diagnosis.spinner.Update(msg)

	return m, cmd
}

// diagnosisHints returns the keys of the tab for the footer. The ones that
// scroll are there when rows of the report are out of sight.
func (m Model) diagnosisHints() []matrix.Hint {
	again := matrix.Hint{Key: "r", Word: m.text("screen.word_check")}
	if len(m.diagnosis.lines) <= m.diagnosis.room {
		return []matrix.Hint{again}
	}

	return []matrix.Hint{{Key: "↑↓", Word: m.text("screen.word_move")}, again}
}

// diagnosisKeysList returns every key of the tab, for the list that ? opens.
func (m Model) diagnosisKeysList() []matrix.Hint {
	d := m.diagnosis
	bindings := []key.Binding{d.keys.rows, d.keys.pages, d.keys.ends, d.keys.check}
	hints := make([]matrix.Hint, 0, len(bindings))

	for _, binding := range bindings {
		help := binding.Help()
		hints = append(hints, matrix.Hint{Key: help.Key, Word: m.text(help.Desc)})
	}

	return hints
}
