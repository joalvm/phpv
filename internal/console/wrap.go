package console

// wrap breaks the text into lines of at most room characters, between its
// words. A command is one word, with its spaces: half of it, pasted in a
// terminal, would run as another command. A word wider than room goes whole
// on a line of its own, so a path can be copied. A line break of the text
// starts a line.
func (t styledText) wrap(room int) []styledText {
	var lines []styledText

	for _, paragraph := range t.paragraphs() {
		lines = append(lines, paragraph.fill(room)...)
	}

	return lines
}

// paragraphs splits the text at its line breaks.
func (t styledText) paragraphs() []styledText {
	var paragraphs []styledText

	from := 0

	for i, r := range t.runes {
		if r == '\n' {
			paragraphs = append(paragraphs, t.slice(from, i))
			from = i + 1
		}
	}

	return append(paragraphs, t.slice(from, len(t.runes)))
}

// words splits the text at its spaces that are not inside a command. A run of spaces splits at its first
// one, and the others stay at the start of the next word, so a text that
// separates two parts with three spaces keeps them when both fit on a line.
func (t styledText) words() []styledText {
	var words []styledText

	i, extra := 0, 0

	for i < len(t.runes) && t.runes[i] == ' ' {
		i++
	}

	for i < len(t.runes) {
		from := i - extra

		for i < len(t.runes) && (t.runes[i] != ' ' || t.inCommand(i)) {
			i++
		}

		words = append(words, t.slice(from, i))

		run := i

		for i < len(t.runes) && t.runes[i] == ' ' {
			i++
		}

		extra = max(i-run-1, 0)
	}

	return words
}

// inCommand reports whether the character at i is inside a command that the
// text marks: in a text whose base is the accent tone, nothing is.
func (t styledText) inCommand(i int) bool {
	return t.base != ToneAccent && t.tones[i] == ToneAccent
}

// unindented returns the text without the spaces at its start.
func (t styledText) unindented() styledText {
	from := 0
	for from < len(t.runes) && t.runes[from] == ' ' {
		from++
	}

	return t.slice(from, len(t.runes))
}

// slice returns the characters from to to of the text.
func (t styledText) slice(from, to int) styledText {
	return styledText{runes: t.runes[from:to], tones: t.tones[from:to], base: t.base}
}

// fill puts the words of a text with no line break in lines of at most room
// characters. A text with no word is one empty line.
func (t styledText) fill(room int) []styledText {
	line := styledText{base: t.base}

	var lines []styledText

	for _, word := range t.words() {
		switch {
		case len(line.runes) == 0:
			line = line.joined(word.unindented())
		case len(line.runes)+1+len(word.runes) <= room:
			line = line.spaced(word)
		default:
			lines = append(lines, line)
			line = styledText{base: t.base}.joined(word.unindented())
		}
	}

	return append(lines, line)
}

// joined returns the text followed by other, with nothing between them.
func (t styledText) joined(other styledText) styledText {
	return styledText{
		runes: append(append([]rune(nil), t.runes...), other.runes...),
		tones: append(append([]Tone(nil), t.tones...), other.tones...),
		base:  t.base,
	}
}

// spaced returns the text followed by a space and other. The space has the
// tone of the characters around it when they share one, so a command of
// several words is one run, and the base tone otherwise.
func (t styledText) spaced(other styledText) styledText {
	tone := t.base
	if before := t.tones[len(t.tones)-1]; before == other.tones[0] {
		tone = before
	}

	space := styledText{runes: []rune{' '}, tones: []Tone{tone}}

	return t.joined(space).joined(other)
}
