package console

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"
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
	c := New(Options{Stdout: &stdout, Stderr: &stderr, Translator: english()})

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
	c := New(Options{Stdout: &stdout, Stderr: &stderr, Translator: english(), JSON: true})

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
		c := New(Options{Stdout: failingWriter{}, Stderr: failingWriter{}, Translator: english(), JSON: mode})

		if err := c.Print("text", result{}); err == nil {
			t.Errorf("Print() with JSON %v on a failing stdout error = nil, want an error", mode)
		}
	}
}

func TestWarn_WritesOnStderrApartFromTheResult(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	c := New(Options{Stdout: &stdout, Stderr: &stderr, Translator: english()})

	if err := c.Print("Using PHP 8.5.13.", result{Version: "8.5.13"}); err != nil {
		t.Fatalf("Print() error = %v", err)
	}

	if err := c.Warn("No php.exe is in the PATH."); err != nil {
		t.Fatalf("Warn() error = %v", err)
	}

	if stdout.String() != "Using PHP 8.5.13.\n" || stderr.String() != "No php.exe is in the PATH.\n" {
		t.Errorf("Print() then Warn() wrote stdout %q, stderr %q, want the result on stdout and the warning on stderr",
			stdout.String(), stderr.String())
	}
}

func TestWarn_JSONModeLeavesTheWarningToTheResult(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	c := New(Options{Stdout: &stdout, Stderr: &stderr, Translator: english(), JSON: true})

	if err := c.Warn("No php.exe is in the PATH."); err != nil {
		t.Fatalf("Warn() error = %v", err)
	}

	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("Warn() in JSON mode wrote stdout %q, stderr %q, want nothing", stdout.String(), stderr.String())
	}
}

func TestWarn_ReturnsAFailedWrite(t *testing.T) {
	t.Parallel()

	c := New(Options{Stdout: &bytes.Buffer{}, Stderr: failingWriter{}, Translator: english()})

	if err := c.Warn("text"); err == nil {
		t.Error("Warn() on a failing stderr error = nil, want an error")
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

// errorBlock returns what an error prints on stderr: a block with its message
// and its hint.
func errorBlock(message, hint string) string {
	return "\n  ERROR  " + message + ".\n\n  → " + hint + "\n"
}

// fakeTranslator gives the texts of one language from a map, so the tests
// of console never depend on the translation files of phpv.
type fakeTranslator map[string]string

// Text formats the text of key with args.
func (f fakeTranslator) Text(key string, args ...any) string {
	return fmt.Sprintf(f[key], args...)
}

// english returns the texts that the tests map errors to: those of a fake
// feature and of a bad usage, and the unexpected error of console; and the
// texts of a question.
func english() fakeTranslator {
	return fakeTranslator{
		"fake.not_installed":          "PHP %s is not installed",
		"fake.not_installed_hint":     "Run `phpv install %s`",
		"fake.active":                 "PHP %s is the active version",
		"fake.active_hint":            "Switch to another version first",
		"fake.unknown_flag":           "unknown flag %s",
		"fake.usage_hint":             "Run %s --help",
		"console.unexpected":          "something unexpected happened",
		"console.unexpected_hint":     "Report it",
		"console.wrong_arguments":     "the number of arguments of %q must be %d",
		"console.few_arguments":       "the number of arguments of %q must be at least %d",
		"console.many_arguments":      "the number of arguments of %q must be at most %d",
		"console.unknown_command":     "unknown command %q in %q",
		"console.usage_hint":          "Run `%s`",
		"fake.install_it":             "Install it now?",
		"console.yes":                 "yes",
		"console.no":                  "no",
		"console.yes_words":           "y,yes",
		"console.no_words":            "n,no",
		"console.percentage":          "%d %%",
		"console.progress_size":       "%s of %s",
		"console.progress_name":       "Downloading %s",
		"console.and_more":            "and more",
		"fake.off":                    "Off:",
		"fake.marks":                  "·  inherits      missing  no DLL",
		"console.badge_php":           "PHP",
		"console.badge_info":          "INFO",
		"console.badge_done":          "DONE",
		"console.badge_warning":       "WARNING",
		"console.badge_error":         "ERROR",
		"console.state_done":          "DONE",
		"console.state_failed":        "FAILED",
		"console.state_does_not_load": "DOES NOT LOAD",
		"console.state_kept":          "KEPT",
		"console.state_already_so":    "ALREADY SO",
		"console.state_installed":     "INSTALLED",
		"console.value":               "%s",
		"console.decimal_mark":        ".",
		"console.megabytes":           "%s MB",
		"console.milliseconds":        "%d ms",
		"console.seconds":             "%s s",
	}
}

// spanish returns the texts of english in Spanish.
func spanish() fakeTranslator {
	return fakeTranslator{
		"fake.not_installed":          "PHP %s no está instalado",
		"fake.not_installed_hint":     "Ejecuta `phpv install %s`",
		"fake.active":                 "PHP %s es la versión activa",
		"fake.active_hint":            "Cambia antes a otra versión",
		"fake.unknown_flag":           "opción desconocida %s",
		"fake.usage_hint":             "Ejecuta %s --help",
		"console.unexpected":          "pasó algo inesperado",
		"console.unexpected_hint":     "Repórtalo",
		"console.wrong_arguments":     "el número de argumentos de %q debe ser %d",
		"console.few_arguments":       "el número de argumentos de %q debe ser al menos %d",
		"console.many_arguments":      "el número de argumentos de %q debe ser como máximo %d",
		"console.unknown_command":     "comando desconocido %q en %q",
		"console.usage_hint":          "Ejecuta `%s`",
		"fake.install_it":             "¿Instalarlo ahora?",
		"console.yes":                 "sí",
		"console.no":                  "no",
		"console.yes_words":           "s, si, sí",
		"console.no_words":            "n, no",
		"console.percentage":          "%d %%",
		"console.progress_size":       "%s de %s",
		"console.progress_name":       "Descargando %s",
		"console.and_more":            "y más",
		"console.badge_php":           "PHP",
		"console.badge_info":          "INFO",
		"console.badge_done":          "LISTO",
		"console.badge_warning":       "AVISO",
		"console.badge_error":         "ERROR",
		"console.state_done":          "LISTO",
		"console.state_failed":        "FALLÓ",
		"console.state_does_not_load": "NO CARGA",
		"console.state_kept":          "CONSERVADA",
		"console.state_already_so":    "YA ESTABA",
		"console.state_installed":     "INSTALADA",
		"console.value":               "%s",
		"console.decimal_mark":        ",",
		"console.megabytes":           "%s MB",
		"console.milliseconds":        "%d ms",
		"console.seconds":             "%s s",
	}
}
