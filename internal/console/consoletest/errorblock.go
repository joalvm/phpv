// Package consoletest holds what the tests of other packages need to read
// the output of the console: the shape of the blocks of an error, a warning
// and the end of a command, a detail and a question.
package consoletest

import (
	"strings"
	"unicode/utf8"
)

// width is the number of columns of a line of the console.
const width = 79

// piece stands for a space that no line breaks at.
const piece = "\u00a0"

// ErrorBlock returns what an error prints on stderr without color: an empty
// line, the badge and the message with its period, an empty line, and the
// hint after an arrow. A message that ends with a period keeps it as it is.
// A line that does not fit in 79 columns breaks between words, and its next
// line goes under the first letter of the text. A word wider than the line
// stays whole, and so does a command, which the text has between backticks, as
// the translation files do.
func ErrorBlock(message, hint string) string {
	return Explained(message) + Next(hint)
}

// Explained returns what an error prints on stderr without color when it
// has no hint: an empty line, and the badge and the message with its period.
func Explained(message string) string {
	if message == "" || message[len(message)-1] != '.' {
		message += "."
	}

	return "\n" + wrapped("  ERROR  ", message)
}

// Template is an error block whose message and hint hold a %s for a value that
// the test knows only when the command runs, like the URL of its server.
type Template struct {
	Message, Hint string
}

// Fill returns the ErrorBlock of the template with value in the place of every
// %s. The lines break after the value is in, as the console breaks them.
func (t Template) Fill(value string) string {
	return ErrorBlock(strings.ReplaceAll(t.Message, "%s", value), strings.ReplaceAll(t.Hint, "%s", value))
}

// Warning returns what a warning prints on stdout without color: an empty
// line, and the badge and the text, in lines that break as those of
// ErrorBlock do.
func Warning(text string) string {
	return Block("WARNING", text)
}

// Next returns what a next step prints without color: an empty line, and the
// arrow with the text, in lines that break as those of ErrorBlock do.
func Next(text string) string {
	return "\n" + wrapped("  → ", text)
}

// Done returns what the closing block prints on stdout without color: an
// empty line, and the badge and the text, in lines that break as those of
// ErrorBlock do.
func Done(text string) string {
	return Block("DONE", text)
}

// Block returns what a block with the word of a badge prints without color: an
// empty line, and the badge and the text, in lines that break as those of
// ErrorBlock do. A test in another language gives the word of that language,
// like AVISO or LISTO.
func Block(badge, text string) string {
	return "\n" + wrapped("  "+badge+"  ", text)
}

// Question returns what a question prints on stderr without color before the
// user answers: an empty line, the question with its answers after its last
// word, in lines that break as those of ErrorBlock do, and the line of the
// arrow, with the cursor after it. choices is the answers of the language, like
// [yes/no] or [sí/no].
func Question(question, choices string) string {
	return "\n" + wrapped("  ", question+" "+choices) + "  › "
}

// Detail returns what a faint detail prints on stderr without color: an empty
// line, and the text under the same indent as the text of a badge line, in
// lines that break as those of ErrorBlock do.
func Detail(text string) string {
	return "\n" + wrapped("  ", text)
}

// Piece returns the text with its spaces in a way that no line breaks at
// them, as the console does with what an argument brings in, like a path
// with spaces or a line of PHP. ErrorBlock, Explained and Detail give the
// spaces back.
func Piece(text string) string {
	return strings.ReplaceAll(text, " ", piece)
}

// Collapsed returns text as one line: each run of white space is one space,
// and the dots that a leader line puts between its label and its datum are
// left out. A test that checks one line of a command reads it so, whatever
// the width at which the console broke it.
func Collapsed(text string) string {
	var words []string

	for _, word := range strings.Fields(text) {
		if strings.Trim(word, ".") != "" {
			words = append(words, word)
		}
	}

	return strings.Join(words, " ")
}

// Unpainted returns text without the sequences of color that the console
// draws: what a terminal that shows no color would show. It differs from text
// only when text holds color.
func Unpainted(text string) string {
	var out strings.Builder

	for rest := text; rest != ""; {
		before, after, found := strings.Cut(rest, "\x1b[")
		out.WriteString(before)

		if !found {
			break
		}

		_, rest, _ = strings.Cut(after, "m")
	}

	return out.String()
}

// wrapped returns the text in lines that start with lead, the first, or
// with as many spaces as lead has, the rest. Each line ends with a line break.
func wrapped(lead, text string) string {
	hang := strings.Repeat(" ", utf8.RuneCountInString(lead))
	room := width - len(hang)

	var out strings.Builder

	line := ""

	for i, part := range strings.Split(text, "`") {
		if i%2 == 1 {
			text = strings.Replace(text, "`"+part+"`", Piece(part), 1)
		}
	}

	flush := func(prefix string) {
		out.WriteString(prefix + line + "\n")
	}

	prefix := lead

	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return r == ' ' }) {
		switch {
		case line == "":
			line = word
		case utf8.RuneCountInString(line)+1+utf8.RuneCountInString(word) <= room:
			line += " " + word
		default:
			flush(prefix)

			prefix, line = hang, word
		}
	}

	flush(prefix)

	return strings.ReplaceAll(out.String(), piece, " ")
}
