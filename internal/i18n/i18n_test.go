package i18n

import (
	"errors"
	"testing"
)

func testPairs() []Pair {
	return []Pair{
		{
			EN: Catalog{"app.greeting": "hello %s", "app.only_english": "only in English"},
			ES: Catalog{"app.greeting": "hola %s"},
		},
		{
			EN: Catalog{"console.count": "%d versions"},
			ES: Catalog{"console.count": "%d versiones"},
		},
	}
}

func TestTranslator_FormatsTheTextOfItsLanguage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		lang Lang
		key  string
		args []any
		want string
	}{
		{name: "english", lang: English, key: "app.greeting", args: []any{"Ana"}, want: "hello Ana"},
		{name: "spanish", lang: Spanish, key: "app.greeting", args: []any{"Ana"}, want: "hola Ana"},
		{name: "second_pair", lang: Spanish, key: "console.count", args: []any{3}, want: "3 versiones"},
		{name: "missing_in_spanish", lang: Spanish, key: "app.only_english", want: "only in English"},
		{name: "missing_in_both", lang: Spanish, key: "app.nowhere", args: []any{"x"}, want: "app.nowhere"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tr, err := NewTranslator(tc.lang, testPairs()...)
			if err != nil {
				t.Fatalf("NewTranslator(%q) error = %v", tc.lang, err)
			}

			if got := tr.Text(tc.key, tc.args...); got != tc.want {
				t.Errorf("Text(%q, %v) in %q = %q, want %q", tc.key, tc.args, tc.lang, got, tc.want)
			}
		})
	}
}

func TestNewTranslator_FailsOnAKeyInTwoPairs(t *testing.T) {
	t.Parallel()

	pairs := []Pair{
		{EN: Catalog{"app.title": "phpv"}, ES: Catalog{"app.title": "phpv"}},
		{EN: Catalog{"app.title": "other"}, ES: Catalog{"app.title": "otro"}},
	}

	_, err := NewTranslator(English, pairs...)

	dup, ok := errors.AsType[*DuplicateKeyError](err)
	if !ok {
		t.Fatalf("NewTranslator(two pairs with app.title) error = %v, want a *DuplicateKeyError", err)
	}

	if dup.Key != "app.title" {
		t.Errorf("DuplicateKeyError.Key = %q, want %q", dup.Key, "app.title")
	}
}

func TestNewTranslator_FailsOnAKeyInTwoSpanishCatalogs(t *testing.T) {
	t.Parallel()

	pairs := []Pair{
		{EN: Catalog{"app.a": "a"}, ES: Catalog{"app.shared": "a"}},
		{EN: Catalog{"app.b": "b"}, ES: Catalog{"app.shared": "b"}},
	}

	if _, err := NewTranslator(English, pairs...); err == nil {
		t.Errorf("NewTranslator(two Spanish catalogs with app.shared) error = nil, want an error")
	}
}
