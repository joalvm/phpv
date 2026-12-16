package composer

import (
	"flag"
	"strconv"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
)

func TestMain(m *testing.M) {
	flag.Bool("update", false, "rewrite the golden files of the tests")
	m.Run()
}

// assertLooks runs phpv with args on a new Service in each look, and compares
// what it printed with the golden file of the look. The file holds stdout,
// and after a line that says so, stderr when it printed something and the
// exit code when it is not 0.
func assertLooks(t *testing.T, setup func(t *testing.T) func() (*Service, error), args ...string) {
	t.Helper()

	assertIn(t, consoletest.Looks(), setup, args...)
}

// assertIn is assertLooks over the looks that it gets.
func assertIn(t *testing.T, in []consoletest.Look, setup func(t *testing.T) func() (*Service, error), args ...string) {
	t.Helper()

	consoletest.EachLook(t, in, func(t *testing.T, l consoletest.Look) string {
		t.Helper()

		got := execute(t, l.Lang, console.Options{Color: l.Color, StderrColor: l.Color}, setup(t), args...)

		var text strings.Builder

		text.WriteString(got.stdout)

		if got.stderr != "" {
			text.WriteString("--- stderr ---\n" + got.stderr)
		}

		if got.code != 0 {
			text.WriteString("--- exit code " + strconv.Itoa(got.code) + " ---\n")
		}

		return text.String()
	})
}

// collapsed returns text on one line, with every run of white space as one
// space and the dots that a leader line puts between its label and its datum
// taken out.
func collapsed(text string) string {
	var words []string

	for _, word := range strings.Fields(text) {
		if strings.Trim(word, ".") != "" {
			words = append(words, word)
		}
	}

	return strings.Join(words, " ")
}
