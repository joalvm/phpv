package screen

import (
	"context"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/doctor"
	"github.com/joalvm/phpv/internal/screen/config"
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
	scrollKeys

	check key.Binding
}

// newDiagnosisKeys returns the keys that the spec gives the tab.
func newDiagnosisKeys() diagnosisKeys {
	return diagnosisKeys{
		scrollKeys: newScrollKeys(),
		check:      key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "screen.key_check")),
	}
}

// diagnosis is the state of the tab of diagnosis: the doctor reads in the
// background, so the screen is never held, and the tab shows the spinner
// until its report comes.
type diagnosis struct {
	background

	keys    diagnosisKeys
	spinner spinner.Model

	// report is what the last read found, and lines the report as it shows
	// in width columns, which scroll moves when they do not fit.
	report doctor.Report
	lines  []string
	width  int
	scroll scroll
}

// newDiagnosis returns the state of a tab that has read nothing.
func newDiagnosis() diagnosis {
	return diagnosis{keys: newDiagnosisKeys(), spinner: spinner.New()}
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

	ctx := d.begin(m.ctx)
	d.lines, d.scroll = nil, scroll{}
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
	if !d.ends(msg.read) {
		return m
	}

	d.report, d.width = msg.report, 0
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

	d.scroll = d.scroll.fit(room, len(d.lines))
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

	return d.scroll.shown(d.lines)
}

// pressInDiagnosis applies a key of the tab: r reads again, and the others
// scroll the report.
func (m Model) pressInDiagnosis(msg tea.KeyPressMsg) Model {
	d := m.diagnosis

	switch {
	case key.Matches(msg, d.keys.check):
		d.abandon()
	case key.Matches(msg, d.keys.rows, d.keys.pages, d.keys.ends):
		d.scroll = d.scroll.moved(msg.String(), len(d.lines))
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
func (m Model) diagnosisHints() []config.Hint {
	again := config.Hint{Key: "r", Word: m.text("screen.word_check")}
	if !m.diagnosis.scroll.hides(len(m.diagnosis.lines)) {
		return []config.Hint{again}
	}

	return []config.Hint{{Key: "↑↓", Word: m.text("screen.word_move")}, again}
}

// diagnosisKeysList returns every key of the tab, for the list that ? opens.
func (m Model) diagnosisKeysList() []config.Hint {
	d := m.diagnosis
	bindings := []key.Binding{d.keys.rows, d.keys.pages, d.keys.ends, d.keys.check}
	hints := make([]config.Hint, 0, len(bindings))

	for _, binding := range bindings {
		help := binding.Help()
		hints = append(hints, config.Hint{Key: help.Key, Word: m.text(help.Desc)})
	}

	return hints
}
