package console

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// prompt is the line that waits for an answer, with the cursor after it.
const prompt = "›"

// Ask asks a question that the user answers yes or no, and returns the
// answer. With Yes, the answer is yes and nothing is asked. With JSON, or
// when stdin or stderr is not a terminal, nothing is asked either, and the
// answer is no. Otherwise Ask prints the text of key after an empty line, with
// the two answers of the language, yes in the warning tone, and a line of
// the arrow below it on stderr, and reads one line from stdin: Enter, or a yes
// word of the language in any case, answers yes, and a no word answers no. Any
// other text prints the line of the arrow again and reads another. The end of
// the input answers no. Its error is a write or a read that failed. With an
// Asker in the options, it prints and reads nothing: the Asker answers.
func (c *Console) Ask(key string, args ...any) (bool, error) {
	if c.opts.Yes {
		return true, nil
	}

	if !c.Interactive() {
		return false, nil
	}

	if c.opts.Asker != nil {
		return c.opts.Asker(Text{Key: key, Args: args})
	}

	// Whatever follows the question starts after an empty line, on either
	// stream: the user has read the question in between.
	defer func() { c.stdout.last, c.stderr.last = blockNone, blockNone }()

	if err := c.write("\n" + c.question(key, args)); err != nil {
		return false, fmt.Errorf("ask %q: %w", key, err)
	}

	for {
		if err := c.write(strings.Repeat(" ", indent) + c.stderr.paintTone(ToneAccent, prompt) + " "); err != nil {
			return false, fmt.Errorf("ask %q: %w", key, err)
		}

		line, err := readLine(c.opts.Stdin)
		if errors.Is(err, io.EOF) {
			return false, c.write("\n")
		}

		if err != nil {
			return false, fmt.Errorf("read the answer to %q: %w", key, err)
		}

		if answer, understood := c.answer(line); understood {
			return answer, nil
		}
	}
}

// question returns the lines of the question of key, each ending in a line
// break, with the answers after its last word.
func (c *Console) question(key string, args []any) string {
	texts := c.opts.Translator

	text := marked(c.render(key, args), TonePlain).spaced(
		literal("[", ToneGood).
			joined(literal(texts.Text("console.yes"), ToneWarning)).
			joined(literal("/"+texts.Text("console.no")+"]", ToneGood)),
	)

	return strings.Join(c.stderr.hanging(strings.Repeat(" ", indent), indent, text), "\n") + "\n"
}

// write prints text on stderr, over no line of progress.
func (c *Console) write(text string) error {
	c.ClearProgress()

	if _, err := io.WriteString(c.stderr.w, text); err != nil {
		return fmt.Errorf("write on stderr: %w", err)
	}

	return nil
}

// Interactive reports whether a question reaches the user: the run has no
// --yes, which answers every question without asking, and no --json, and
// stdin and stderr are terminals, since a question whose text goes to a file
// is one that no one sees, unless an Asker answers it. A command whose answer
// only the user can give, like "I saved the file", checks it before it goes
// on, since Ask answers without asking when it is false.
func (c *Console) Interactive() bool {
	return !c.opts.Yes && !c.opts.JSON && (c.opts.Asker != nil || c.opts.StdinIsTerminal && c.opts.StderrIsTerminal)
}

// Yes reports whether the run has --yes, which answers every question with
// yes without asking, and lets a command take a choice that it would ask for.
func (c *Console) Yes() bool {
	return c.opts.Yes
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

// answer returns what line answers, and whether it answers at all: nothing but
// spaces, as Enter gives, is yes, and so is a yes word of the language, in any
// case. A no word is no. Any other text is no answer.
func (c *Console) answer(line string) (yes, understood bool) {
	line = strings.TrimSpace(line)
	if line == "" || c.isWord(line, "console.yes_words") {
		return true, true
	}

	return false, c.isWord(line, "console.no_words")
}

// isWord reports whether text is one of the words of the list of key, in any
// case.
func (c *Console) isWord(text, key string) bool {
	for word := range strings.SplitSeq(c.opts.Translator.Text(key), ",") {
		if strings.EqualFold(strings.TrimSpace(word), text) {
			return true
		}
	}

	return false
}
