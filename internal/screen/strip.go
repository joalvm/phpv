package screen

import (
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/screen/window"
)

// ask returns the screen with a question above its footer.
func (m Model) ask(text console.Text, yes, no tea.Cmd) Model {
	m.strip = m.strip.Ask(window.Question{Text: text, Yes: yes, No: no})

	return m
}

// asking reports whether a question waits for its answer.
func (m Model) asking() bool {
	return m.strip.Asking()
}

// hidesText reports whether what is above the footer takes the place of the
// text of the row in a list.
func (m Model) hidesText() bool {
	return m.strip.HidesText()
}

// tell returns the screen with the message said above its footer.
func (m Model) tell(said *window.Notice) Model {
	m.strip = m.strip.Tell(said)

	return m
}

// later returns the screen with the message said waiting until nothing else is
// above the footer.
func (m Model) later(said *window.Notice) Model {
	m.strip = m.strip.Later(said)

	return m
}

// relay shows what waits for its turn above the footer, the question of the
// change that runs first.
func (m Model) relay() Model {
	m.strip, m.work.Work = m.strip.Relay(m.work.Work)

	return m
}

// answer takes the key of a question.
func (m Model) answer(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	var cmd tea.Cmd

	m.strip, cmd = m.strip.Answer(m.look(), msg)

	return m, cmd
}

// problemLines returns what a tab that could not read shows in place of what it
// has: the error, with its hint.
func (m Model) problemLines(err error) []string {
	return m.look().ProblemLines(err, m.frameWidth())
}

// printed returns the lines that print writes on a console as wide as the
// terminal of the screen.
func (m Model) printed(print func(c *console.Console) error) []string {
	return m.look().Printed(print)
}

// fitted returns lines wrapped to width.
func (m Model) fitted(lines []string, width int) []string {
	return m.look().Fitted(lines, width)
}
