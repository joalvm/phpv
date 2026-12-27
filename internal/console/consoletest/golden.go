package consoletest

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/i18n"
)

// Look is how a command shows in the terminal: in a language, with or
// without color.
type Look struct {
	Name  string
	Lang  i18n.Lang
	Color bool
}

// Looks returns the three looks that a golden test reads: English with and
// without color, and Spanish without it. The color of a tone does not depend
// on the language.
func Looks() []Look {
	return []Look{
		{Name: "english", Lang: i18n.English},
		{Name: "english_color", Lang: i18n.English, Color: true},
		{Name: "spanish", Lang: "es"},
	}
}

// EachLook runs show in a parallel subtest of each look of in, and compares
// what it returns with the golden file of that subtest. The golden files are
// in the testdata folder of the package under test.
func EachLook(t *testing.T, in []Look, show func(t *testing.T, l Look) string) {
	t.Helper()

	for _, l := range in {
		t.Run(l.Name, func(t *testing.T) {
			t.Parallel()

			Golden(t, show(t, l))
		})
	}
}

// Golden compares got with testdata/<name of the test>.golden, or rewrites
// the file when the tests run with -update. A subtest has its file in a
// folder that its test names. The package under test registers the flag
// with flag.Bool("update", false, ...) in its TestMain.
func Golden(t *testing.T, got string) {
	t.Helper()

	name := filepath.Join("testdata", filepath.FromSlash(t.Name())+".golden")

	if updating(t) {
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			t.Fatalf("create the folder of %s: %v", name, err)
		}

		if err := os.WriteFile(name, []byte(got), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	want, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	if got != string(want) {
		t.Errorf("output differs from %s\ngot:\n%s\nwant:\n%s", name, got, want)
	}
}

// updating reports whether the tests run with -update, which rewrites the
// files that they compare with.
func updating(tb testing.TB) bool {
	tb.Helper()

	update := flag.Lookup("update")
	if update == nil {
		tb.Fatal("the package registers no -update flag: add flag.Bool(\"update\", false, ...) to its TestMain")
	}

	return update.Value.String() == "true"
}
