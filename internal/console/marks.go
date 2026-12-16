package console

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
)

// While a text is formatted and wrapped, two characters of the private use
// area stand in for what an argument brings in: a space, which is no place
// to wrap, and a backtick, which marks no command. The wrapped text shows
// them as the space and the backtick they stand for.
const (
	protectedSpace = '\ue000'
	protectedTick  = '\ue001'
)

// A Toned argument shows between two marks of the private use area, which
// show as nothing: the one that opens it is toneMark plus its tone, and the
// one that closes it is endMark.
const (
	toneMark = '\ue100'
	endMark  = '\ue0ff'
)

// commandMark is the character that opens and closes a command in a text of
// the translation files.
const commandMark = '`'

// argument is a value that a text takes. It prints as its verb asks, and
// then protects what it printed: a path with spaces stays in one piece when
// the line wraps, and a backtick in it marks no command.
type argument struct {
	value any
}

// Format prints the value as the verb of the text asks, and protects the
// result.
func (a argument) Format(f fmt.State, verb rune) {
	_, _ = io.WriteString(f, protect(fmt.Sprintf(verbOf(f, verb), a.value)))
}

// verbOf returns the verb that fmt is formatting, with its flags, width and
// precision, so the value prints as the text asked.
func verbOf(f fmt.State, verb rune) string {
	var spec strings.Builder

	spec.WriteByte('%')

	for _, flag := range "+-# 0" {
		if f.Flag(int(flag)) {
			spec.WriteRune(flag)
		}
	}

	if width, ok := f.Width(); ok {
		spec.WriteString(strconv.Itoa(width))
	}

	if precision, ok := f.Precision(); ok {
		spec.WriteByte('.')
		spec.WriteString(strconv.Itoa(precision))
	}

	spec.WriteRune(verb)

	return spec.String()
}

// Toned is a text that an argument brings in, with a tone of its own inside
// a text of another tone. It reaches the text protected, as any argument
// does, so a line breaks around it and never inside it.
type Toned struct {
	Text string
	Tone Tone
}

// Quote returns text in the color of the terminal, in a text of any tone: what
// something outside phpv wrote, like a line that PHP printed, reads as it was
// written.
func Quote(text string) Toned { return Toned{Text: text, Tone: TonePlain} }

// Name returns text in strong tone, for the name of what a command is about,
// like the project of phpv sync.
func Name(text string) Toned { return Toned{Text: text, Tone: ToneStrong} }

// toned returns the text between its marks, protected as an argument is.
func (t Toned) toned() string {
	return string(toneMark+rune(t.Tone)) + protect(t.Text) + string(endMark)
}

// isToneMark reports whether r opens a Toned.
func isToneMark(r rune) bool {
	return r >= toneMark && r <= toneMark+rune(ToneRule)
}

// protect replaces the spaces and the backticks of text with the characters
// that stand in for them. A character that stands in already, or that marks
// a tone, is replaced with the replacement character, so no argument can pass
// for the text of phpv.
func protect(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return protectedSpace
		case r == commandMark:
			return protectedTick
		case r == protectedSpace, r == protectedTick, r == endMark, isToneMark(r):
			return unicode.ReplacementChar
		}

		return r
	}, text)
}

// restore returns the character that r shows as.
func restore(r rune) rune {
	switch r {
	case protectedSpace:
		return ' '
	case protectedTick:
		return commandMark
	}

	return r
}

// render returns the text of key, formatted with args. An argument that is a
// Text is a text of phpv: it is rendered first, with its marks. A List is
// names that the user or the machine gave, with commas between them, and a Names
// is the same, with the word for "and" before the last one: a line breaks
// between two of them. A Toned is a text with a tone of its own. Any other is
// what the user or the machine gave, and reaches the text protected.
func (c *Console) render(key string, args []any) string {
	wrapped := make([]any, len(args))

	for i, arg := range args {
		switch value := arg.(type) {
		case Text:
			wrapped[i] = c.render(value.Key, value.Args)
		case List:
			wrapped[i] = List(protectedAll(value)).String()
		case Names:
			wrapped[i] = Names(protectedAll(value)).In(c.opts.Translator)
		case Toned:
			wrapped[i] = value.toned()
		default:
			wrapped[i] = argument{value: arg}
		}
	}

	return c.opts.Translator.Text(key, wrapped...)
}

// text returns the text of key, formatted with args, as one plain string:
// without the marks of its commands, and with what its arguments brought in
// as it was. It is the text of an error in a JSON document.
func (c *Console) text(key string, args []any) string {
	return marked(c.render(key, args), TonePlain).String()
}

// styledText is a text and the tone of each of its characters.
type styledText struct {
	runes []rune
	tones []Tone

	// base is the tone of the characters that no command marks.
	base Tone
}

// marked reads a formatted text, in which what is between two backticks is
// a command, and what is between the marks of a Toned has its tone: it keeps
// the text without the marks, the command in the accent tone and the rest in
// base.
func marked(text string, base Tone) styledText {
	t := styledText{base: base}
	inCommand, inToned := false, false

	var spanTone Tone

	for _, r := range text {
		switch {
		case r == commandMark:
			inCommand = !inCommand

			continue
		case isToneMark(r):
			inToned, spanTone = true, Tone(r-toneMark)

			continue
		case r == endMark:
			inToned = false

			continue
		}

		tone := base

		switch {
		case inToned:
			tone = spanTone
		case inCommand:
			tone = ToneAccent
		}

		t.runes = append(t.runes, r)
		t.tones = append(t.tones, tone)
	}

	return t
}

// literal is a text of one tone that marks no command, like the chain of an
// error, whose backticks are its own.
func literal(text string, tone Tone) styledText {
	t := styledText{base: tone}

	for _, r := range text {
		t.runes = append(t.runes, r)
		t.tones = append(t.tones, tone)
	}

	return t
}

// String returns the text as it shows, without tones.
func (t styledText) String() string {
	return restored(t.runes)
}

// restored returns runes as they show.
func restored(runes []rune) string {
	shown := make([]rune, len(runes))
	for i, r := range runes {
		shown[i] = restore(r)
	}

	return string(shown)
}

// paintOn returns the text as it prints on s: each run of characters of one
// tone inside the sequence of that tone, when s shows color.
func (t styledText) paintOn(s *stream) string {
	var out strings.Builder

	for from := 0; from < len(t.runes); {
		to := from
		for to < len(t.runes) && t.tones[to] == t.tones[from] {
			to++
		}

		out.WriteString(s.paintTone(t.tones[from], restored(t.runes[from:to])))

		from = to
	}

	return out.String()
}

// paintTone returns text inside the sequence of tone when the stream shows
// color and the tone has one.
func (s *stream) paintTone(tone Tone, text string) string {
	sequence := toneSequence(tone)
	if !s.color || sequence == "" || text == "" {
		return text
	}

	return sequence + text + sgrReset
}
