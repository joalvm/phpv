package i18n

import "strings"

// Choose returns the language phpv speaks, first match wins: PHPV_LANG
// when it is en or es; then the first non-empty of LC_ALL, LC_MESSAGES
// and LANG, as POSIX reads them; then the user's UI language; then
// English. lookup reads one environment variable, like os.Getenv, so
// tests choose a language without touching the process.
func Choose(lookup func(string) string, uiLanguage string) Lang {
	switch lang := Lang(lookup("PHPV_LANG")); lang {
	case English, Spanish:
		return lang
	}

	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := lookup(name); value != "" {
			return byPrefix(value)
		}
	}

	return byPrefix(uiLanguage)
}

// byPrefix reads a locale, like es_ES.UTF-8, or a language tag, like
// es-MX: Spanish when it starts with es, English otherwise.
func byPrefix(locale string) Lang {
	if strings.HasPrefix(locale, "es") {
		return Spanish
	}

	return English
}
