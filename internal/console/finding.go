package console

import "strings"

// Finding is a problem that a check found: what it is, what was found, and
// what to do about it.
type Finding struct {
	// Title names the problem in a few words, with no period.
	Title Text

	// Found says what was found. The screen ends it with a period.
	Found Text

	// Fix is what to do, one step on each line after an arrow, each ending
	// with a period. A command that the text marks with backticks may
	// wrap, like any other text.
	Fix []Text
}

// Finding prints f as one block: its title in strong text, what was found,
// and each step of the fix after an arrow. Findings in a row are blocks of
// their own, each after an empty line.
func (c *Console) Finding(f Finding) error {
	s := &c.stdout
	margin := strings.Repeat(" ", indent)

	lines := s.hanging(margin, indent, marked(c.render(f.Title.Key, f.Title.Args), ToneStrong))
	lines = append(lines, s.hanging(margin, indent, marked(c.sentence(f.Found), TonePlain))...)

	for _, step := range f.Fix {
		lines = append(lines, s.arrowed(marked(c.sentence(step), TonePlain))...)
	}

	return c.emit(s, blockFinding, lines)
}

// Way prints what to do about a problem as one line after an arrow: each of
// steps ends with a period, as the steps of a Finding do, and they follow one
// another on the same line. The line wraps under its first letter, like any
// block of next steps.
func (c *Console) Way(steps ...Text) error {
	sentences := make([]string, len(steps))
	for i, step := range steps {
		sentences[i] = c.sentence(step)
	}

	return c.next(&c.stdout, marked(strings.Join(sentences, " "), TonePlain))
}

// sentence renders text and ends it with a period when it has none.
func (c *Console) sentence(text Text) string {
	sentence := c.render(text.Key, text.Args)
	if !strings.HasSuffix(sentence, ".") {
		sentence += "."
	}

	return sentence
}

// FindingOf returns the finding of a check that could not run because of
// err: its message as what was found, and its hint, when it has one, as the
// fix, worded as Report words them. An error is found as Report finds it,
// in the chain first and then in table.
func FindingOf(title Text, err error, table Table) Finding {
	user := userError(err, table)
	finding := Finding{Title: title, Found: Text{Key: user.MessageKey, Args: user.MessageArgs}}

	if user.HintKey != "" {
		finding.Fix = []Text{{Key: user.HintKey, Args: user.HintArgs}}
	}

	return finding
}
