package phpmanual

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// firstLine returns the first sentence of paragraphs that says what a
// directive or an extension does, or an empty text when none does.
func firstLine(paragraphs []string) string {
	for _, paragraph := range paragraphs {
		for _, sentence := range sentences(paragraph) {
			if saysWhatItDoes(sentence) {
				return sentence
			}
		}
	}

	return ""
}

// sentences splits a paragraph. A period inside parentheses or after an
// abbreviation ends none, and a colon only ends the last one.
func sentences(paragraph string) []string {
	var found []string

	start, depth := 0, 0

	for i := range len(paragraph) {
		switch paragraph[i] {
		case '(':
			depth++
		case ')':
			depth = max(depth-1, 0)
		}

		if depth == 0 && endsSentence(paragraph, i) {
			found = append(found, paragraph[start:i+1])
			start = i + 2
		}
	}

	if start < len(paragraph) {
		found = append(found, paragraph[start:])
	}

	return found
}

// endsSentence reports whether the mark at i ends a sentence with more text
// after it.
func endsSentence(paragraph string, i int) bool {
	if !strings.ContainsRune(".?!", rune(paragraph[i])) || i+1 >= len(paragraph) || paragraph[i+1] != ' ' {
		return false
	}

	before := paragraph[:i+1]
	word := strings.ToLower(strings.TrimLeft(before[strings.LastIndexByte(before, ' ')+1:], "("))

	return !slices.Contains([]string{"e.g.", "i.e.", "vs.", "p.ej.", "ej.", "p."}, word)
}

// saysWhatItDoes reports whether sentence says more than since which version
// something exists, what the default is, or which other directive to look
// at. One that ends in a colon needs what follows it.
func saysWhatItDoes(sentence string) bool {
	if sentence == "" || strings.HasSuffix(sentence, ":") {
		return false
	}

	return !slices.ContainsFunc(emptyKinds(), func(kind *regexp.Regexp) bool { return kind.MatchString(sentence) })
}

// emptyKinds matches the sentences that say nothing about what the thing
// does: its version, its default value, or another name to look at.
func emptyKinds() []*regexp.Regexp {
	const versions = `(PHP )?\d+(\.\d+)*((,| and| or| y| e| o) (PHP )?\d+(\.\d+)*)*`

	return []*regexp.Regexp{
		// Since which version.
		regexp.MustCompile(`^(Available|Introduced|Added)( only)? (as of|since|in) ` + versions + `\.$`),
		regexp.MustCompile(`^(Disponible|Introducido|Añadido)( solo| sólo)? (a partir de|desde|en) (la versión )?` +
			versions + `\.$`),
		// What the default is.
		regexp.MustCompile(`^(&?\w+|"[^"]*"|'[^']*') (by default|is the default)\.$`),
		regexp.MustCompile(`^(&?\w+|"[^"]*"|'[^']*') (por omisión|por defecto)\.$`),
		// Which other one to look at, by its name. A page of the manual has
		// a title, not a name, and stays.
		regexp.MustCompile(`^(See|See also|Refer to) [a-z0-9_.]+\.$`),
		regexp.MustCompile(`^(Ver|Véase|Vea|Consulte)( también| tambien)? [a-z0-9_.]+\.$`),
	}
}

func TestSentences(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, paragraph string
		want            []string
	}{
		{name: "none", paragraph: ""},
		{name: "two", paragraph: "One. Two", want: []string{"One.", "Two"}},
		{
			name:      "abbreviations",
			paragraph: "A path, e.g. /tmp, i.e. a folder. Por ej. esta.",
			want:      []string{"A path, e.g. /tmp, i.e. a folder.", "Por ej. esta."},
		},
		{
			name:      "period_in_parentheses",
			paragraph: "Sets it (not used. Really) here. Then.",
			want:      []string{"Sets it (not used. Really) here.", "Then."},
		},
		{name: "colon_inside", paragraph: "Modes: a, b. Then.", want: []string{"Modes: a, b.", "Then."}},
		{name: "version", paragraph: "As of PHP 8.5.0, it works.", want: []string{"As of PHP 8.5.0, it works."}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := sentences(tc.paragraph); !slices.Equal(got, tc.want) {
				t.Errorf("sentences(%q) = %q, want %q", tc.paragraph, got, tc.want)
			}
		})
	}
}

func TestSaysWhatItDoes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		sentence string
		want     bool
	}{
		{sentence: "Disponible a partir de PHP 8.5.12, 8.4.27, 8.3.36 y 8.2.35."},
		{sentence: "Available as of PHP 8.5.0."},
		{sentence: "false por omisión."},
		{sentence: "See docref_root."},
		{sentence: "Ver también ignore_user_abort."},
		{sentence: "Consulte también docref_root."},
		{sentence: "Véase Línea de Comandos.", want: true},
		{sentence: "For typical usage, this option accepts one of four string values:"},
		{sentence: "As of PHP 8.0.0, this directive limits the depth.", want: true},
		{sentence: "Sets the value that is used by default.", want: true},
	}

	for _, tc := range cases {
		t.Run(tc.sentence, func(t *testing.T) {
			t.Parallel()

			if got := saysWhatItDoes(tc.sentence); got != tc.want {
				t.Errorf("saysWhatItDoes(%q) = %t, want %t", tc.sentence, got, tc.want)
			}
		})
	}
}
