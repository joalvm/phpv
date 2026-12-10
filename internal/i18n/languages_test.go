package i18n

import (
	"regexp"
	"testing"
)

func TestLanguages_EnglishFirstThenEachCodeOnce(t *testing.T) {
	t.Parallel()

	langs := languages()
	if len(langs) == 0 || langs[0] != English {
		t.Fatalf("languages() = %v, want English first", langs)
	}

	// The language choice compares codes in lowercase.
	code := regexp.MustCompile(`^[a-z]{2}$`)
	seen := map[Lang]bool{}

	for _, lang := range langs {
		if !code.MatchString(string(lang)) {
			t.Errorf("languages() holds %q, want a two-letter ISO 639-1 code in lowercase", lang)
		}

		if seen[lang] {
			t.Errorf("languages() holds %q twice", lang)
		}

		seen[lang] = true
	}
}
