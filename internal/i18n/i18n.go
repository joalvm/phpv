// Package i18n chooses the language phpv speaks and gives every text in
// it, from the translation files embedded in phpv: one folder per
// language in locales, with one TOML file per package. It reads no
// environment itself: app hands it what to read, so a test chooses a
// language without touching the process.
package i18n

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/pelletier/go-toml/v2"
)

// Lang is a language phpv speaks, by its two-letter ISO 639-1 code.
type Lang string

// English is the one language phpv names in code: the first of the list,
// the fallback of every text another language lacks, and the reference
// that every other language is checked against.
const English Lang = "en"

// errUnknownLanguage is the error of New for a language that is not in
// the list of languages phpv speaks.
var errUnknownLanguage = errors.New("the language is not in the list of phpv")

// Translator gives the texts of one language, with English as the
// fallback.
type Translator struct {
	// lang is the language of texts.
	lang Lang

	// texts and english map each key, like app.root_short, to its text.
	texts   map[string]string
	english map[string]string
}

// New returns the translator of lang, from the translation files embedded
// in phpv. A text that lang lacks falls back to English. A language that
// is not in the list is an error.
func New(lang Lang) (*Translator, error) {
	fsys, err := locales()
	if err != nil {
		return nil, err
	}

	return newFrom(fsys, languages(), lang)
}

// newFrom returns the translator of lang from the translation files in
// fsys, which holds the folder of each language at its root. langs is the
// list of the languages phpv speaks.
func newFrom(fsys fs.FS, langs []Lang, lang Lang) (*Translator, error) {
	if !slices.Contains(langs, lang) {
		return nil, fmt.Errorf("translate into %q: %w", lang, errUnknownLanguage)
	}

	english, err := readTexts(fsys, English)
	if err != nil {
		return nil, err
	}

	if lang == English {
		return &Translator{lang: lang, texts: english, english: english}, nil
	}

	texts, err := readTexts(fsys, lang)
	if err != nil {
		return nil, err
	}

	return &Translator{lang: lang, texts: texts, english: english}, nil
}

// Language returns the language that t speaks, for the data that comes with
// its own text in each one, like the lines of the PHP manual.
func (t *Translator) Language() Lang {
	return t.lang
}

// readTexts reads every translation file of lang into one map, each text
// under the key that code reads it by. A file that is not valid TOML, or
// that holds a value that is not a string, is an error: the test of the
// translation files reports it first.
func readTexts(fsys fs.FS, lang Lang) (map[string]string, error) {
	files, err := translationFiles(fsys, lang)
	if err != nil {
		return nil, err
	}

	texts := map[string]string{}

	for _, file := range files {
		data, err := fs.ReadFile(fsys, file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		var names map[string]string
		if err := toml.Unmarshal(data, &names); err != nil {
			return nil, fmt.Errorf("decode %s: %w", file, err)
		}

		for name, text := range names {
			texts[textKey(file, name)] = text
		}
	}

	return texts, nil
}

// Text returns the text of key in the translator's language, formatted
// with args. A text that the language lacks falls back to English, and a
// key missing in both returns the key itself: a gap shows in a test and
// never stops a command.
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
