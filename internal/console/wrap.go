package console

// wrap breaks the text into lines of at most room characters, between its
// words. A word wider than room goes whole on a line of its own, so a path
// can be copied. A line break of the text starts a line.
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

// words splits the text at its spaces. A space that an argument brought in
// is no split.
func (t styledText) words() []styledText {
	var words []styledText

	from := 0

	for i := 0; i <= len(t.runes); i++ {
		if i < len(t.runes) && t.runes[i] != ' ' {
			continue
		}

		if i > from {
			words = append(words, t.slice(from, i))
		}

		from = i + 1
	}

	return words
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
			line = line.joined(word)
		case len(line.runes)+1+len(word.runes) <= room:
			line = line.spaced(word)
		default:
			lines = append(lines, line)
			line = styledText{base: t.base}.joined(word)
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
