package i18n

// languages returns the languages phpv speaks, English first: English is
// the fallback of every text another language lacks, and the reference
// that the test of the translation files checks every other language
// against. A new language is its folder in locales and its code here.
func languages() []Lang {
	return []Lang{English, "es"}
}
