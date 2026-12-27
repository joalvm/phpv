package i18n

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"
	"testing/fstest"
)

// fixture returns a locales folder of English and Spanish, where Spanish
// lacks one text of English.
func fixture() fstest.MapFS {
	return fstest.MapFS{
		"en/app.toml": tomlFile(`
greeting = "hello %s"
only_english = "only in English"
`),
		"en/console.toml": tomlFile(`count = "versions installed: %d"`),
		"es/app.toml":     tomlFile(`greeting = "hola %s"`),
		"es/console.toml": tomlFile(`count = "versiones instaladas: %d"`),
	}
}

// fixtureWith returns the fixture with the file at name replaced by text.
func fixtureWith(name, text string) fstest.MapFS {
	fsys := fixture()
	fsys[name] = tomlFile(text)

	return fsys
}

func TestNewFrom_GivesTheTextsOfItsLanguage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		lang Lang
		key  string
		args []any
		want string
	}{
		{name: "english", lang: English, key: "app.greeting", args: []any{"Ana"}, want: "hello Ana"},
		{name: "spanish", lang: "es", key: "app.greeting", args: []any{"Ana"}, want: "hola Ana"},
		{name: "second_file", lang: "es", key: "console.count", args: []any{3}, want: "versiones instaladas: 3"},
		{name: "missing_in_spanish", lang: "es", key: "app.only_english", want: "only in English"},
		{name: "missing_in_both", lang: "es", key: "app.nowhere", args: []any{"x"}, want: "app.nowhere"},
		{name: "name_without_its_file", lang: English, key: "greeting", want: "greeting"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tr, err := newFrom(fixture(), []Lang{English, "es"}, tc.lang)
			if err != nil {
				t.Fatalf("newFrom(%q) error = %v", tc.lang, err)
			}

			if got := tr.Text(tc.key, tc.args...); got != tc.want {
				t.Errorf("Text(%q, %v) in %q = %q, want %q", tc.key, tc.args, tc.lang, got, tc.want)
			}
		})
	}
}

func TestNewFrom_FailsOnALanguageOutsideTheList(t *testing.T) {
	t.Parallel()

	// fr has a folder, but the list decides which languages phpv speaks.
	fsys := fixtureWith("fr/app.toml", `greeting = "bonjour %s"`)

	for _, lang := range []Lang{"fr", "", "EN"} {
		if _, err := newFrom(fsys, []Lang{English, "es"}, lang); !errors.Is(err, errUnknownLanguage) {
			t.Errorf("newFrom(%q) error = %v, want errUnknownLanguage", lang, err)
		}
	}
}

func TestNewFrom_FailsOnAFileThatHoldsMoreThanTexts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		fsys fstest.MapFS
	}{
		{name: "spanish_file_that_is_not_toml", fsys: fixtureWith("es/app.toml", `greeting = "hola %s`)},
		{name: "spanish_number", fsys: fixtureWith("es/app.toml", "greeting = 3")},
		{name: "spanish_table", fsys: fixtureWith("es/app.toml", "[greeting]\ntext = \"hola %s\"\n")},
		{name: "english_file_that_is_not_toml", fsys: fixtureWith("en/console.toml", `count = "versions`)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if _, err := newFrom(tc.fsys, []Lang{English, "es"}, "es"); err == nil {
				t.Errorf("newFrom(es) error = nil, want an error")
			}
		})
	}
}

func TestNewFrom_ReturnsAFolderOrFileItCannotRead(t *testing.T) {
	t.Parallel()

	for _, unreadable := range []string{"en", "es", "en/app.toml", "es/console.toml"} {
		fsys := failingFS{files: fixture(), name: unreadable}

		if _, err := newFrom(fsys, []Lang{English, "es"}, "es"); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("newFrom(es) with %s unreadable error = %v, want fs.ErrPermission", unreadable, err)
		}
	}
}

func TestNew_ReadsEveryLanguageOfTheList(t *testing.T) {
	t.Parallel()

	for _, lang := range languages() {
		if _, err := New(lang); err != nil {
			t.Errorf("New(%q) error = %v, want the translator of the embedded files", lang, err)
		}
	}

	// Every code of the list is in lowercase, so EN stays outside it
	// whatever language phpv learns.
	if _, err := New("EN"); !errors.Is(err, errUnknownLanguage) {
		t.Errorf("New(EN) error = %v, want errUnknownLanguage", err)
	}
}

func TestTranslator_PluralPicksTheFormOfACount(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"en/app.toml": tomlFile("votes_one = \"%d vote\"\nvotes_many = \"%d votes\"\n"),
		"es/app.toml": tomlFile("votes_one = \"%d voto\"\nvotes_many = \"%d votos\"\n"),
	}

	tests := []struct {
		lang Lang
		n    int
		want string
	}{
		{lang: English, n: 0, want: "0 votes"},
		{lang: English, n: 1, want: "1 vote"},
		{lang: English, n: 2, want: "2 votes"},
		{lang: English, n: 21, want: "21 votes"},
		{lang: "es", n: 0, want: "0 votos"},
		{lang: "es", n: 1, want: "1 voto"},
		{lang: "es", n: 2, want: "2 votos"},
		{lang: "es", n: 21, want: "21 votos"},
	}

	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s_%d", tc.lang, tc.n), func(t *testing.T) {
			t.Parallel()

			tr, err := newFrom(fsys, []Lang{English, "es"}, tc.lang)
			if err != nil {
				t.Fatalf("newFrom(%q) error = %v", tc.lang, err)
			}

			if got := tr.Text(tr.Plural("app.votes", tc.n), tc.n); got != tc.want {
				t.Errorf("Text(Plural(app.votes, %d)) in %q = %q, want %q", tc.n, tc.lang, got, tc.want)
			}
		})
	}
}

func TestTranslator_SaysTheLanguageItSpeaks(t *testing.T) {
	t.Parallel()

	for _, lang := range []Lang{English, "es"} {
		translator, err := New(lang)
		if err != nil {
			t.Fatalf("New(%q) error = %v", lang, err)
		}

		if got := translator.Language(); got != lang {
			t.Errorf("Language() = %q, want %q", got, lang)
		}
	}
}
