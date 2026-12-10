// Package console is where phpv meets the terminal. It prints a result as
// text or as one JSON document, asks the questions that a user answers
// yes or no, and turns an error into the line or the document a user
// reads and the exit code a script reads. Use cases never print: every
// command speaks through a console, so every output follows the same
// rules.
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
	// type an answer. Without it, a question asks nothing.
	StdinIsTerminal bool

	// Yes answers yes to every question, without asking.
	Yes bool

	// Translator gives the texts of errors and questions in the user's
	// language.
	Translator translator

	// JSON prints every result and every error as one JSON document on
	// stdout, the one stream a script reads. A question asks nothing then.
	JSON bool

	// Verbose adds the full error chain, in English, as one more line on
	// stderr.
	Verbose bool
}

// Console prints what a command gives the user.
type Console struct {
	opts Options
}

// New returns a console that prints as opts says.
func New(opts Options) *Console {
	return &Console{opts: opts}
}

// Print writes a result: text and a newline in text mode, or value as one
// JSON document in JSON mode.
func (c *Console) Print(text string, value any) error {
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
