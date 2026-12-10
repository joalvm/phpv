package phpini

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// testExtensionDir is the extension_dir of the rendering tests, with a
// space and a letter beyond ASCII in the name of its user.
const testExtensionDir = `C:\Users\Zoë Doe\AppData\Local\phpv\versions\8.5\ext`

// readBase returns testdata/render/php.ini-development, a short stand-in
// for the base of a build, with LF line endings and a final one.
func readBase(t *testing.T) []byte {
	t.Helper()

	path := filepath.Join("testdata", "render", "php.ini-development")

	base, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return base
}

// renderedConfig is what the rendering tests give a version: an
// extension of each kind, a value with a ; and an expression.
func renderedConfig() mergeResult {
	return mergeResult{
		extensions: map[string]extensionKind{
			"xdebug":  zendExtension,
			"gd":      normalExtension,
			"opcache": zendExtension,
			"curl":    normalExtension,
		},
		settings: map[string]string{
			"xdebug.mode":     "debug",
			"memory_limit":    "-1",
			"include_path":    `.;C:\php\pear`,
			"error_reporting": "E_ALL & ~E_DEPRECATED",
		},
	}
}

// baseVariants returns base with LF and with CRLF line endings, each with
// and without a final line ending.
func baseVariants(base []byte) map[string][]byte {
	crlf := bytes.ReplaceAll(base, []byte("\n"), []byte("\r\n"))

	return map[string][]byte{
		"lf":                         base,
		"lf_without_final_newline":   bytes.TrimSuffix(base, []byte("\n")),
		"crlf":                       crlf,
		"crlf_without_final_newline": bytes.TrimSuffix(crlf, []byte("\r\n")),
	}
}

func TestRender_AddsTheBlockAfterTheBase(t *testing.T) {
	t.Parallel()

	for name, base := range baseVariants(readBase(t)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := render(base, testExtensionDir, renderedConfig())

			if !bytes.HasPrefix(got, base) {
				t.Errorf("render(%q) = %q, want the base unchanged at its start", base, got)
			}

			assertGolden(t, got)
		})
	}
}

func TestRender_WritesValuesAsPHPReadsThem(t *testing.T) {
	t.Parallel()

	// Each directive names the side of the rule that its value shows.
	config := mergeResult{settings: map[string]string{
		"bare.expression":         "E_ALL & ~(E_NOTICE | E_DEPRECATED)",
		"bare.minus_one":          "-1",
		"bare.none":               "none",
		"bare.null":               "NULL",
		"bare.on":                 "On",
		"bare.phrase":             "hello world",
		"bare.size":               "128M",
		"escaped.dollar":          `C:\$x`,
		"escaped.final_backslash": `C:\php\`,
		"escaped.unc":             `\\server\share`,
		"escaped.variable":        "${HOME}",
		"quoted.apostrophe":       "it's",
		"quoted.boolean_first":    "yes please",
		"quoted.boolean_last":     "say yes",
		"quoted.boolean_negated":  "!On",
		"quoted.boolean_operand":  "E_ALL & yes",
		"quoted.boolean_grouped":  "(On)",
		"quoted.empty":            "",
		"quoted.exclamation":      "Hello!",
		"quoted.leading_space":    " leading space",
		"quoted.null_first":       "null value",
		"quoted.open_operator":    "E_ALL &",
		"quoted.open_parenthesis": "(E_ALL",
		"quoted.parentheses":      `C:\Program Files (x86)\php\error.log`,
		"quoted.semicolon":        "a;b",
		"quoted.url":              "phpstorm://open?file=%f&line=%l",
	}}

	got := render([]byte("[PHP]\n"), `\\server\share\phpv\versions\8.5\ext`, config)

	assertGolden(t, got)
}

func TestIniValue_KeepsABooleanOrNullWordBareOnlyAlone(t *testing.T) {
	t.Parallel()

	for _, word := range []string{"true", "FALSE", "On", "oFF", "yes", "No", "NONE", "null"} {
		if got := iniValue(word); got != word {
			t.Errorf("iniValue(%q) = %s, want it bare", word, got)
		}

		for _, value := range []string{word + " x", "x " + word, "E_ALL & " + word, "~" + word, "(" + word + ")"} {
			if got, want := iniValue(value), `"`+value+`"`; got != want {
				t.Errorf("iniValue(%q) = %s, want %s", value, got, want)
			}
		}
	}
}

func TestIniValue_KeepsBareOnlyAnExpression(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "size", value: "128M", want: "128M"},
		{name: "boolean", value: "On", want: "On"},
		{name: "boolean_that_starts_a_word", value: "onwards now", want: "onwards now"},
		{name: "boolean_inside_a_word", value: "on-call", want: "on-call"},
		{name: "boolean_in_a_phrase", value: "yes please", want: `"yes please"`},
		{name: "null_in_a_phrase", value: "null value", want: `"null value"`},
		{name: "negative_number", value: "-1", want: "-1"},
		{name: "decimal", value: "1.5", want: "1.5"},
		{name: "phrase", value: "hello world", want: "hello world"},
		{name: "operators_with_spaces", value: "E_ALL & ~(E_NOTICE | E_DEPRECATED)", want: "E_ALL & ~(E_NOTICE | E_DEPRECATED)"},
		{name: "operators_without_spaces", value: "E_ALL|E_STRICT^E_NOTICE", want: "E_ALL|E_STRICT^E_NOTICE"},
		{name: "space_after_unary", value: "E_ALL & ~ E_DEPRECATED", want: "E_ALL & ~ E_DEPRECATED"},
		{name: "unary_twice", value: "~!E_ALL", want: "~!E_ALL"},
		{name: "spaces_inside_parentheses", value: "( (E_ALL) )", want: "( (E_ALL) )"},
		{name: "url", value: "phpstorm://open?file=%f&line=%l", want: `"phpstorm://open?file=%f&line=%l"`},
		{name: "path_with_parentheses", value: `C:\Program Files (x86)\php\error.log`, want: `"C:\Program Files (x86)\php\error.log"`},
		{name: "apostrophe", value: "it's", want: `"it's"`},
		{name: "exclamation_after_a_word", value: "Hello!", want: `"Hello!"`},
		{name: "unclosed_parenthesis", value: "(E_ALL", want: `"(E_ALL"`},
		{name: "unopened_parenthesis", value: "E_ALL)", want: `"E_ALL)"`},
		{name: "empty_parentheses", value: "()", want: `"()"`},
		{name: "operator_without_operand", value: "E_ALL &", want: `"E_ALL &"`},
		{name: "operator_alone", value: "~", want: `"~"`},
		{name: "operator_twice", value: "E_ALL && E_NOTICE", want: `"E_ALL && E_NOTICE"`},
		{name: "word_before_parenthesis", value: "E_ALL (E_NOTICE)", want: `"E_ALL (E_NOTICE)"`},
		{name: "leading_space", value: " leading space", want: `" leading space"`},
		{name: "trailing_space", value: "E_ALL ", want: `"E_ALL "`},
		{name: "two_spaces_between_words", value: "hello  world", want: `"hello  world"`},
		{name: "tab_between_words", value: "hello\tworld", want: "\"hello\tworld\""},
		{name: "semicolon", value: "a;b", want: `"a;b"`},
		{name: "comma", value: "debug,develop", want: `"debug,develop"`},
		{name: "letter_beyond_ascii", value: "Zoë", want: `"Zoë"`},
		{name: "empty", value: "", want: `""`},
		{name: "path", value: `C:\php\ext`, want: `"C:\php\ext"`},
		{name: "unc_path", value: `\\server\share`, want: `"\\\server\share"`},
		{name: "final_backslash", value: `C:\php\`, want: `"C:\php\\"`},
		{name: "backslash_alone", value: `\`, want: `"\\"`},
		{name: "backslash_before_dollar", value: `C:\$x`, want: `"C:\\\$x"`},
		{name: "dollar", value: "$x", want: `"\$x"`},
		{name: "variable", value: "${HOME}", want: `"\${HOME}"`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := iniValue(tc.value); got != tc.want {
				t.Errorf("iniValue(%q) = %s, want %s", tc.value, got, tc.want)
			}
		})
	}
}
