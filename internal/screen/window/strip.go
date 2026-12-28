package window

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
)

// NoticeKind is how a notice reads: what came of an action, something that
// needs a look, or what went wrong.
type NoticeKind int

// The kinds of notice.
const (
	Done NoticeKind = iota
	Warning
	Problem
)

// NoticeMsg is what a part of a window tells it after a key, a save or a read,
// which the window shows until the next key. A notice with Err is a failure of
// a use case, with its hint; any other says Text. A notice with both says in
// Text what was done before the error.
type NoticeMsg struct {
	Kind NoticeKind
	Text console.Text
	Err  error

	// Chain asks to show the chain of Err too, as the hint of an error that
	// phpv did not expect sends the user to it.
	Chain bool

	// Backups are the files that keep the php.ini that a save replaced, which
	// the notice says after what was done.
	Backups []string

	// Read is true for a notice of a read, which waits for the message that is
	// above the footer, so the result of a save is read first.
	Read bool
}

// Notice is what a window tells the user above its footer: the result of an
// action, or a question of yes or no. A message stays until the next key, which
// does its work too, and a question takes only its answers.
type Notice struct {
	// Say is the message, when there is no question and no printed block.
	Say NoticeMsg

	// Printed is the block that a change printed as it ended, which is the
	// message when it is not empty. Its lines are as the command wrote them.
	Printed []string

	// Question is the question that waits for an answer, or nil.
	Question *Question
}

// Question is a question of yes or no.
type Question struct {
	Text console.Text

	// Yes is what the window does when the user answers yes, and No what it
	// does for a no or esc. Either may be nil.
	Yes, No tea.Cmd
}

// Strip is the room above the footer: the notice that shows, and the ones that
// wait until it goes away.
type Strip struct {
	Notice *Notice
	held   []*Notice
}

// Ask returns the strip with question above the footer.
func (s Strip) Ask(question Question) Strip {
	s.Notice = &Notice{Question: &question}

	return s
}

// Asking reports whether a question waits for its answer.
func (s Strip) Asking() bool {
	return s.Notice != nil && s.Notice.Question != nil
}

// HidesText reports whether what is above the footer takes the place of the
// text of the row in a list: a message does, and a question goes below it.
func (s Strip) HidesText() bool {
	return s.Notice != nil && !s.Asking()
}

// Tell returns the strip with the message said above the footer, in the place
// of the message that was there. It never takes the place of a question, whose
// answer may be what a change waits for: the message then shows after it.
func (s Strip) Tell(said *Notice) Strip {
	if s.Asking() {
		return s.Later(said)
	}

	s.Notice = said

	return s
}

// Later returns the strip with the message said waiting until nothing else is
// above the footer.
func (s Strip) Later(said *Notice) Strip {
	s.held = append(slices.Clone(s.held), said)

	return s
}

// Clear returns the strip without the notice that shows, which the next key
// takes away.
func (s Strip) Clear() Strip {
	s.Notice = nil

	return s
}

// Relay shows what waits for its turn above the footer, once no question is
// open: first the question of the change of work, so an answer never reaches a
// question that the user did not read, and then, when the place is empty, the
// first message that waits. It returns the work without the question that it
// showed.
func (s Strip) Relay(work Work) (Strip, Work) {
	if s.Asking() {
		return s, work
	}

	if asked := work.Asked; asked != nil {
		if s.Notice != nil {
			s = s.Later(s.Notice)
		}

		work.Asked = nil

		return s.Ask(Question{Text: asked.Text, Yes: Answer(asked.Reply, true), No: Answer(asked.Reply, false)}), work
	}

	if s.Notice == nil && len(s.held) > 0 {
		s.Notice, s.held = s.held[0], s.held[1:]
	}

	return s, work
}

// Answer takes the key of a question: a yes does what the question holds, a
// no or esc drops the question, and any other key does nothing.
func (s Strip) Answer(look Look, msg tea.KeyPressMsg) (Strip, tea.Cmd) {
	if !s.Asking() {
		return s, nil
	}

	asked := s.Notice.Question

	switch {
	case key.Matches(msg, NewKeys().Back) || look.isAnswer("console.no_words", msg.String()):
		return s.Clear(), asked.No
	case look.isAnswer("console.yes_words", msg.String()):
		return s.Clear(), asked.Yes
	}

	return s, nil
}

// Lines returns the lines of the notice at width, in two parts: done holds the
// blocks that tell what was done, which are the first to go when the window has
// no room for all, and rest the others. A message is the block that its command
// prints, with the empty line that every block has before it, and a question is
// one line with its two answers after it.
func (s Strip) Lines(look Look, width int) (done, rest []string) {
	switch {
	case s.Notice == nil:
		return nil, nil
	case s.Notice.Question != nil:
		return nil, look.questionLines(s.Notice.Question, width)
	}

	say := s.Notice.Say

	switch {
	case len(s.Notice.Printed) > 0:
		done = look.Fitted(append([]string{""}, s.Notice.Printed...), width)
		if say.Err == nil {
			return done, nil
		}
	case say.Err != nil && say.Text.Key != "":
		before := NoticeMsg{Kind: Done, Text: say.Text, Backups: say.Backups}
		done = look.Fitted(look.messageLines(before), width)
	}

	return done, look.Fitted(look.messageLines(say), width)
}

// noBreak is the space between the key of an answer and its word, where a
// question does not wrap.
const noBreak = "\u00a0"

// questionLines returns the line of a question, with the key of each answer
// strong and its word faint. In a terminal too narrow for it, the line goes on
// under its first word.
func (l Look) questionLines(q *Question, width int) []string {
	line := l.Text(q.Text.Key, q.Text.Args...)

	if yes, no := l.Words("console.yes_words"), l.Words("console.no_words"); len(yes) > 0 && len(no) > 0 {
		line += "   " +
			l.Paint(console.ToneStrong, yes[0]) + noBreak + l.Paint(console.ToneFaint, l.Text("console.yes")) + "   " +
			l.Paint(console.ToneStrong, no[0]) + noBreak + l.Paint(console.ToneFaint, l.Text("console.no"))
	}

	var lines []string

	for part := range strings.SplitSeq(ansi.Wrap(line, max(width-len(Indentation), 1), " "), "\n") {
		lines = append(lines, Indentation+strings.ReplaceAll(part, noBreak, " "))
	}

	return lines
}

// ProblemLines returns what a part of a window that could not read shows in
// place of what it has: the error, with its hint.
func (l Look) ProblemLines(err error, width int) []string {
	return l.Fitted(WithoutBlankTop(l.messageLines(NoticeMsg{Err: err})), width)
}

// messageLines returns the block that a command prints for msg: its badge
// and its text, the hint of an error after an arrow, and after what was done,
// where the replaced php.ini are.
func (l Look) messageLines(msg NoticeMsg) []string {
	return l.Printed(func(c *console.Console) error {
		var err error

		switch {
		case msg.Err != nil:
			err = c.ProblemOf(msg.Err, l.Errors)
		case msg.Kind == Done:
			err = l.done(c, msg)
		case msg.Kind == Warning:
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

// done prints what msg says was done, and where the replaced php.ini are.
func (l Look) done(c *console.Console, msg NoticeMsg) error {
	if err := c.Done(msg.Text.Key, msg.Text.Args...); err != nil || l.Backups == nil {
		return err
	}

	return l.Backups(c, msg.Backups)
}
