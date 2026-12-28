package syncwindow

import (
	"strconv"
	"strings"
	"testing"
)

// tienda is the machine of the approved screens of the box of PHP: the shop of
// the screen sync on PHP 8.5.13, with 8.4.28 installed too and five versions
// that downloads.php.net publishes.
func tienda(t *testing.T) machine {
	t.Helper()

	m := shop(t, "gd", "intl")
	m.stand = stand{
		installed: []string{"8.4.28"},
		published: []string{"8.6.0", "8.5.13", "8.4.28", "8.3.37", "8.2.36"},
		support:   supported("8.6", "8.5", "8.4", "8.3", "8.2"),
	}

	return m
}

// legacy is the machine of the approved screen sync-choose-php-refused: a
// project that does not admit the active PHP 8.5, with 17 extensions, two of
// them missing.
func legacy() machine {
	builtIn := []string{
		"ctype", "dom", "filter", "hash", "iconv", "json", "libxml", "pcre", "pdo", "session", "simplexml", "spl",
		"tokenizer", "xml", "xmlwriter",
	}
	required := []string{`"php": ">=8.1 <8.5"`}

	for _, name := range append([]string{"redis", "pcntl"}, builtIn...) {
		required = append(required, strconv.Quote("ext-"+name)+`: "*"`)
	}

	return machine{
		builtIn: builtIn, seen: builtIn,
		manifest: `{"name": "acme/tienda-legacy", "require": {` + strings.Join(required, ", ") + `}}`,
		stand: stand{
			installed: []string{"8.4.28"},
			published: []string{"8.6.0", "8.5.13", "8.4.28", "8.3.37", "8.2.36", "8.1.34", "8.0.30", "7.4.33"},
			support: map[string]string{
				"8.6": "stable", "8.5": "stable", "8.4": "stable", "8.3": "security", "8.2": "security",
				"8.1": "eol", "8.0": "eol", "7.4": "eol",
			},
		},
	}
}

// supported returns the minors with a support that has not ended.
func supported(minors ...string) map[string]string {
	states := map[string]string{}
	for _, minor := range minors {
		states[minor] = "stable"
	}

	return states
}
