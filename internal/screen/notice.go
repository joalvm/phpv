package screen

import (
	"bytes"
	"io"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/screen/config"
)

// notice is what the screen tells the user above its footer: the result of an
// action, or a question of yes or no. A message stays until the next key,
// which does its work too, and a question takes only its answers.
type notice struct {
	// say is the message, when there is no question and no printed block.
	say config.NoticeMsg

	// printed is the block that a change printed as it ended, which is the
	// message when it is not empty. Its lines are as the command wrote them.
	printed []string

	// question is the question that waits for an answer, or nil.
	question *question
}

// question is a question of yes or no.
type question struct {
	text console.Text

	// yes is what the screen does when the user answers yes, and no what it
	// does for a no or esc. Either may be nil.
	yes, no tea.Cmd
}

// ask returns the screen with a question above its footer.
func (m Model) ask(text console.Text, yes, no tea.Cmd) Model {
	m.notice = &notice{question: &question{text: text, yes: yes, no: no}}

	return m
}

// asking reports whether a question waits for its answer.
func (m Model) asking() bool {
	return m.notice != nil && m.notice.question != nil
}

// hidesText reports whether what is above the footer takes the place of the
// text of the row in a list: a message does, and a question goes below it.
func (m Model) hidesText() bool {
	return m.notice != nil && !m.asking()
}

// tell returns the screen with the message said above its footer, in the place
// of the message that was there. It never takes the place of a question, whose
// answer may be what a change waits for: the message then shows after it.
func (m Model) tell(said *notice) Model {
	if m.asking() {
		return m.later(said)
	}

	m.notice = said

	return m
}

// later returns the screen with the message said waiting until nothing else is
// above the footer.
func (m Model) later(said *notice) Model {
	m.held = append(slices.Clone(m.held), said)

	return m
}

// relay shows what waits for its turn above the footer, once no question is
// open: first the question of the change that runs, so an answer never reaches a
// question that the user did not read, and then, when the place is empty, the
// first message that waits.
func (m Model) relay() Model {
	if m.asking() {
		return m
	}

	if asked := m.work.asked; asked != nil {
		if m.notice != nil {
			m = m.later(m.notice)
		}

		m.work.asked = nil

		return m.ask(asked.text, answering(asked.reply, true), answering(asked.reply, false))
	}

	if m.notice == nil && len(m.held) > 0 {
		m.notice, m.held = m.held[0], m.held[1:]
	}

	return m
}

// answer takes the key of a question: a yes does what the question holds, a
// no or esc drops the question, and any other key does nothing.
func (m Model) answer(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	asked := m.notice.question

	switch {
	case key.Matches(msg, m.keys.back) || m.isAnswer("console.no_words", msg.String()):
		m.notice = nil

		return m, asked.no
	case m.isAnswer("console.yes_words", msg.String()):
		m.notice = nil

		return m, asked.yes
	}

	return m, nil
}

// isAnswer reports whether name, the name of a key, is one of the letters of
// the list of key, in any case.
func (m Model) isAnswer(listKey, name string) bool {
	return slices.ContainsFunc(m.words(listKey), func(word string) bool {
		return strings.EqualFold(word, name)
	})
}

// words returns the words of the list of key that one key types: the letters.
func (m Model) words(listKey string) []string {
	var letters []string

	for word := range strings.SplitSeq(m.text(listKey), ",") {
		if word = strings.TrimSpace(word); ansi.StringWidth(word) == 1 {
			letters = append(letters, word)
		}
	}

	return letters
}

// noticeLines returns the lines of the notice at the width of the frame, in two
// parts: done holds the blocks that tell what was done, which are the first to
// go when the frame has no room for all, and rest the others. A message is the
// block that its command prints, with the empty line that every block has
// before it, and a question is one line with its two answers after it.
func (m Model) noticeLines(width int) (done, rest []string) {
	switch {
	case m.notice == nil:
		return nil, nil
	case m.notice.question != nil:
		return nil, m.questionLines(m.notice.question, width)
	}

	say := m.notice.say

	switch {
	case len(m.notice.printed) > 0:
		done = m.fitted(append([]string{""}, m.notice.printed...), width)
		if say.Err == nil {
			return done, nil
		}
	case say.Err != nil && say.Text.Key != "":
		before := config.NoticeMsg{Kind: config.Done, Text: say.Text, Backups: say.Backups}
		done = m.fitted(m.messageLines(before, width), width)
	}

	return done, m.fitted(m.messageLines(say, width), width)
}

// noBreak is the space between the key of an answer and its word, where a
// question does not wrap.
const noBreak = "\u00a0"

// questionLines returns the line of a question, with the key of each answer
// strong and its word faint. In a terminal too narrow for it, the line goes on
// under its first word.
func (m Model) questionLines(q *question, width int) []string {
	line := m.text(q.text.Key, q.text.Args...)

	if yes, no := m.words("console.yes_words"), m.words("console.no_words"); len(yes) > 0 && len(no) > 0 {
		line += "   " +
			m.paint(console.ToneStrong, yes[0]) + noBreak + m.paint(console.ToneFaint, m.text("console.yes")) + "   " +
			m.paint(console.ToneStrong, no[0]) + noBreak + m.paint(console.ToneFaint, m.text("console.no"))
	}

	var lines []string

	for part := range strings.SplitSeq(ansi.Wrap(line, max(width-len(indentation), 1), " "), "\n") {
		lines = append(lines, indentation+strings.ReplaceAll(part, noBreak, " "))
	}

	return lines
}

// problemLines returns what a tab that could not read shows in place of what it
// has: the error, with its hint.
func (m Model) problemLines(err error) []string {
	width := m.frameWidth()

	return m.fitted(withoutBlankTop(m.messageLines(config.NoticeMsg{Err: err}, width)), width)
}

// messageLines returns the block that a command prints for msg: its badge
// and its text, the hint of an error after an arrow, and after what was done,
// where the replaced php.ini are.
func (m Model) messageLines(msg config.NoticeMsg, width int) []string {
	return m.printed(func(c *console.Console) error {
		var err error

		switch {
		case msg.Err != nil:
			err = c.ProblemOf(msg.Err, m.opts.Errors)
		case msg.Kind == config.Done:
			if err = c.Done(msg.Text.Key, msg.Text.Args...); err == nil {
				err = phpini.PrintBackups(c, msg.Backups)
			}
		case msg.Kind == config.Warning:
			err = c.Warning(msg.Text.Key, msg.Text.Args...)
		default:
			err = c.Problem(msg.Text.Key, msg.Text.Args...)
		}

		if err != nil || msg.Err == nil || !msg.Chain {
			return err
		}

		return c.Chain(msg.Err)
	})
}

// withoutBlankTop returns lines without the empty line that a block of a command
// starts with.
func withoutBlankTop(lines []string) []string {
	if len(lines) > 0 && lines[0] == "" {
		return lines[1:]
	}

	return lines
}

// consoleOn returns a console of the screen that prints on out, as wide as the
// terminal.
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

// printed returns the lines that print writes on a console as wide as the
// terminal of the screen, as its last block printed them.
func (m Model) printed(print func(c *console.Console) error) []string {
	var out bytes.Buffer

	if err := print(m.consoleOn(&out)); err != nil {
		return nil
	}

	return strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
}

// fitted returns lines wrapped to width, so a line of a narrow terminal goes on
// in the next one, under its first letter, and loses nothing.
func (m Model) fitted(lines []string, width int) []string {
	var fitted []string

	for _, line := range lines {
		text := strings.TrimLeft(line, " ")
		margin := line[:len(line)-len(text)]

		for part := range strings.SplitSeq(ansi.Wrap(text, max(width-len(margin), 1), " "), "\n") {
			fitted = append(fitted, strings.TrimRight(margin+part, " "))
		}
	}

	return fitted
}
