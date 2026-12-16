package console

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// Ask asks a question that the user answers yes or no, and returns the
// answer. With Yes, the answer is yes and nothing is asked. With JSON, or
// when stdin is not a terminal, nothing is asked either, and the answer is
// no. Otherwise Ask prints question and the choices of the language on
// stderr, and reads one line from stdin: Enter, or a yes word of the
// language in any case, answers yes; anything else, and the end of the
// input, answers no. Its error is a write or a read that failed.
func (c *Console) Ask(question string) (bool, error) {
	if c.opts.Yes {
		return true, nil
	}

	if c.opts.JSON || !c.opts.StdinIsTerminal {
		return false, nil
	}

	c.ClearProgress()

	choices := c.opts.Translator.Text("console.question_choices")
	if _, err := fmt.Fprintf(c.opts.Stderr, "%s %s ", question, choices); err != nil {
		return false, fmt.Errorf("ask %q: %w", question, err)
	}

	line, err := readLine(c.opts.Stdin)
	if errors.Is(err, io.EOF) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("read the answer to %q: %w", question, err)
	}

	return c.isYes(line), nil
}

// Interactive reports whether a question reaches the user: the run has no
// --yes, which answers every question without asking, and no --json, and
// stdin is a terminal. A command whose answer only the user can give, like
// "I saved the file", checks it before it goes on, since Ask answers
// without asking when it is false.
func (c *Console) Interactive() bool {
	return !c.opts.Yes && !c.opts.JSON && c.opts.StdinIsTerminal
}

// readLine reads one line from r a byte at a time, so it never reads past
// the line: the next question reads the next one. It returns the line
// without its end, or io.EOF when the input ends before the line does.
func readLine(r io.Reader) (string, error) {
	var line []byte

	b := make([]byte, 1)

	for {
		n, err := r.Read(b)
		if n == 1 && b[0] == '\n' {
			return string(line), nil
		}

		line = append(line, b[:n]...)

		if err != nil {
			return "", err
		}
	}
}

// isYes reports whether answer says yes: nothing but spaces, as Enter
// gives, or one of the yes words of the language, in any case.
func (c *Console) isYes(answer string) bool {
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return true
	}

	for word := range strings.SplitSeq(c.opts.Translator.Text("console.yes_words"), ",") {
		if strings.EqualFold(strings.TrimSpace(word), answer) {
			return true
		}
	}

	return false
}
