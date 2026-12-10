package i18n

import (
	"slices"
	"strings"
)

// Choose returns the language phpv speaks, from the list of languages,
// first match wins: PHPV_LANG when its language is in the list; then the
// first non-empty of LC_ALL, LC_MESSAGES and LANG, as POSIX reads them,
// which chooses English when its language is not in the list; then the
// user's UI language when its language is in the list; then English.
// lookup reads one environment variable, like os.Getenv, so tests choose
// a language without touching the process.
func Choose(lookup func(string) string, uiLanguage string) Lang {
	return choose(languages(), lookup, uiLanguage)
}

// choose is Choose over the languages of langs.
func choose(langs []Lang, lookup func(string) string, uiLanguage string) Lang {
	if lang := languageOf(lookup("PHPV_LANG")); slices.Contains(langs, lang) {
		return lang
	}

	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := lookup(name); value != "" {
			return orEnglish(langs, languageOf(value))
		}
	}

	return orEnglish(langs, languageOf(uiLanguage))
}

// languageOf returns the language of a locale, like es_ES.UTF-8, or of a
// language tag, like es-MX: its letters before the first _, -, . or @,
// in lowercase.
func languageOf(value string) Lang {
	if end := strings.IndexAny(value, "_-.@"); end >= 0 {
		value = value[:end]
	}

	return Lang(strings.ToLower(value))
}

// orEnglish returns lang when langs holds it, and English otherwise.
func orEnglish(langs []Lang, lang Lang) Lang {
	if slices.Contains(langs, lang) {
		return lang
	}

	return English
}
