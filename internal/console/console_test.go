package console

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/i18n"
)

func TestMain(m *testing.M) {
	flag.Bool("update", false, "rewrite the golden files of the tests")
	m.Run()
}

type result struct {
	Version string   `json:"version"`
	Active  bool     `json:"active"`
	Tags    []string `json:"tags"`
}

func TestPrint_TextModeWritesTheTextAndANewline(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	c := New(Options{Stdout: &stdout, Stderr: &stderr, Translator: testTranslator(t, i18n.English)})

	if err := c.Print("PHP 8.5.1 <active> & ready", result{Version: "8.5.1"}); err != nil {
		t.Fatalf("Print() error = %v", err)
	}

	assertGolden(t, stdout.Bytes())

	if stderr.Len() != 0 {
		t.Errorf("Print() wrote %q on stderr, want nothing", stderr.String())
	}
}

func TestPrint_JSONModeWritesOneDocument(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	c := New(Options{Stdout: &stdout, Stderr: &stderr, Translator: testTranslator(t, i18n.English), JSON: true})

	value := result{Version: "8.5.1", Active: true, Tags: []string{"nts", "x64 <vs17>"}}
	if err := c.Print("PHP 8.5.1", value); err != nil {
		t.Fatalf("Print() error = %v", err)
	}

	assertGolden(t, stdout.Bytes())

	if stderr.Len() != 0 {
		t.Errorf("Print() wrote %q on stderr, want nothing", stderr.String())
	}
}

func TestPrint_ReturnsAFailedWrite(t *testing.T) {
	t.Parallel()

	for _, mode := range []bool{false, true} {
		c := New(Options{Stdout: failingWriter{}, Stderr: failingWriter{}, Translator: testTranslator(t, i18n.English), JSON: mode})

		if err := c.Print("text", result{}); err == nil {
			t.Errorf("Print() with JSON %v on a failing stdout error = nil, want an error", mode)
		}
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, os.ErrClosed
}

// assertGolden compares got with testdata/<TestName>.golden, and rewrites
// the file instead when the tests run with -update.
func assertGolden(t *testing.T, got []byte) {
	t.Helper()

	name := filepath.Join("testdata", t.Name()+".golden")

	if flag.Lookup("update").Value.String() == "true" {
		if err := os.WriteFile(name, got, 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	want, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	if !bytes.Equal(got, want) {
		t.Errorf("output differs from %s\ngot:\n%s\nwant:\n%s", name, got, want)
	}
}

// testTranslator returns a translator with the catalogs of console and of
// a fake feature that the tests map errors to.
func testTranslator(t *testing.T, lang i18n.Lang) *i18n.Translator {
	t.Helper()

	feature := i18n.Pair{
		EN: i18n.Catalog{
			"versions.not_installed":      "PHP %s is not installed",
			"versions.not_installed_hint": "Run phpv install %s",
			"versions.active":             "PHP %s is the active version",
			"versions.active_hint":        "Switch to another version first",
			"app.unknown_flag":            "unknown flag %s",
			"app.usage_hint":              "Run %s --help",
		},
		ES: i18n.Catalog{
			"versions.not_installed":      "PHP %s no está instalado",
			"versions.not_installed_hint": "Ejecuta phpv install %s",
			"versions.active":             "PHP %s es la versión activa",
			"versions.active_hint":        "Cambia antes a otra versión",
			"app.unknown_flag":            "opción desconocida %s",
			"app.usage_hint":              "Ejecuta %s --help",
		},
	}

	tr, err := i18n.NewTranslator(lang, feature, i18n.Pair{EN: MessagesEN(), ES: MessagesES()})
	if err != nil {
		t.Fatalf("NewTranslator() error = %v", err)
	}

	return tr
}
