// Package console is where phpv meets the terminal. It prints a result as
// the blocks of the terminal spec, or as one JSON document, asks the
// questions that a user answers yes or no, and turns an error into the
// block or the document a user reads and the exit code a script reads.
// Use cases never print: every command speaks through a console, so every
// output follows the same rules.
package console

import (
	"encoding/json"
	"fmt"
	"io"
)

// Options configures a console.
type Options struct {
	Stdout io.Writer
	Stderr io.Writer

	// Stdin is where a question reads its answer.
	Stdin io.Reader

	// StdinIsTerminal reports that Stdin is a terminal, where someone can
	// type an answer. A question asks only where StderrIsTerminal is true
	// too.
	StdinIsTerminal bool

	// Yes answers yes to every question, without asking.
	Yes bool

	// Asker, when it is not nil, answers every question that the user would
	// answer, in place of the line that Ask prints and reads: the full screen
	// has no line to read, and asks in its own way. It gets the question, and
	// its answer or its error is that of Ask. A question that Yes answers, or
	// that JSON leaves unasked, does not reach it.
	Asker func(Text) (bool, error)

	// Translator gives the texts of blocks, errors and questions in the
	// user's language.
	Translator translator

	// JSON prints every result and every error as one JSON document on
	// stdout, the one stream a script reads. A question asks nothing then.
	JSON bool

	// Color paints what goes to stdout in the color of its tone. StderrColor
	// does the same for stderr, which is a terminal or a file apart from
	// stdout. Without them, the output holds no escape byte.
	Color       bool
	StderrColor bool

	// Width returns how many columns the terminal of Stdout has, and
	// StderrWidth the one of Stderr, or 0 when the stream is no terminal, as
	// nil does. Each block asks again, so it follows a window that changes
	// size.
	Width       func() int
	StderrWidth func() int

	// Verbose adds the full error chain, in English, as one more line on
	// stderr.
	Verbose bool

	// StderrIsTerminal reports that Stderr is a terminal, where a question
	// reaches the user and a line of progress can be rewritten in place.
	// Without it, a question asks nothing and Progress writes nothing.
	StderrIsTerminal bool
}

// Console prints what a command gives the user.
type Console struct {
	opts Options

	// stdout and stderr hold what each stream needs to print blocks.
	stdout stream
	stderr stream

	// closing holds the lines of the blocks printed since the last row of a
	// step, which Closing returns.
	closing []string

	// outcome is set by a DONE or a WARNING block in closing.
	outcome bool

	// progressWidth is how many characters the line of progress that shows
	// has, or 0 when none shows.
	progressWidth int
}

// New returns a console that prints as opts says.
func New(opts Options) *Console {
	return &Console{
		opts:   opts,
		stdout: stream{w: opts.Stdout, color: opts.Color, terminal: opts.Width, silent: opts.JSON},
		stderr: stream{w: opts.Stderr, color: opts.StderrColor, terminal: opts.StderrWidth},
	}
}

// Print writes a result: text and a newline in text mode, or value as one
// JSON document in JSON mode.
func (c *Console) Print(text string, value any) error {
	c.ClearProgress()

	if c.opts.JSON {
		return c.writeJSON(value)
	}

	if _, err := fmt.Fprintln(c.opts.Stdout, text); err != nil {
		return fmt.Errorf("print the result: %w", err)
	}

	return nil
}

func (c *Console) writeJSON(value any) error {
	encoder := json.NewEncoder(c.opts.Stdout)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")

	if err := encoder.Encode(value); err != nil {
		return fmt.Errorf("print the result as JSON: %w", err)
	}

	return nil
}
