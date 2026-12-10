// Package i18n chooses the language phpv speaks and looks its texts up in
// the catalogs each package brings. It reads no environment itself: app
// hands it what to read, so a test chooses a language without touching
// the process.
package i18n

import "fmt"

// Lang is a language phpv speaks.
type Lang string

// The languages phpv speaks.
const (
	English Lang = "en"
	Spanish Lang = "es"
)

// Catalog maps a key, like app.root_short, to its text in one language.
type Catalog map[string]string

// Pair holds the English and the Spanish catalog of one package.
type Pair struct {
	EN Catalog
	ES Catalog
}

// DuplicateKeyError reports a key that two pairs define.
type DuplicateKeyError struct {
	Key string
}

// Error names the key that two catalogs define.
func (e *DuplicateKeyError) Error() string {
	return "key " + e.Key + " is in two catalogs"
}

// Translator returns the texts of every catalog in one language.
type Translator struct {
	texts   Catalog
	english Catalog
}

// NewTranslator builds the translator of lang from every pair. Two pairs
// that define the same key are an error, because one would hide the
// other.
func NewTranslator(lang Lang, pairs ...Pair) (*Translator, error) {
	english, err := merge(pairs, func(p Pair) Catalog { return p.EN })
	if err != nil {
		return nil, err
	}

	spanish, err := merge(pairs, func(p Pair) Catalog { return p.ES })
	if err != nil {
		return nil, err
	}

	if lang == Spanish {
		return &Translator{texts: spanish, english: english}, nil
	}

	return &Translator{texts: english, english: english}, nil
}

func merge(pairs []Pair, side func(Pair) Catalog) (Catalog, error) {
	merged := Catalog{}

	for _, pair := range pairs {
		for key, text := range side(pair) {
			if _, found := merged[key]; found {
				return nil, &DuplicateKeyError{Key: key}
			}

			merged[key] = text
		}
	}

	return merged, nil
}

// Text returns the text of key in the translator's language, formatted
// with args. A key missing in Spanish falls back to English, and a key
// missing in both returns the key itself: a gap shows in a test and never
// stops a command.
func (t *Translator) Text(key string, args ...any) string {
	text, found := t.texts[key]
	if !found {
		text, found = t.english[key]
	}

	if !found {
		return key
	}

	return fmt.Sprintf(text, args...)
}
