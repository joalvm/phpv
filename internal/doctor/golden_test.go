package doctor

import (
	"bytes"
	"flag"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
)

func TestMain(m *testing.M) {
	flag.Bool("update", false, "rewrite the golden files of the tests")
	m.Run()
}

// commandsIn returns the commands of the doctor in look l, and the buffers
// that they print on: stdout and stderr.
func commandsIn(t *testing.T, l consoletest.Look) (commands, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()

	translator, err := i18n.New(l.Lang)
	if err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer

	out := console.New(console.Options{
		Stdout: &stdout, Stderr: &stderr, Stdin: strings.NewReader(""), Translator: translator,
		Color: l.Color, StderrColor: l.Color,
	})

	return commands{texts: translator, out: out, errors: notAJunctionTable()}, &stdout, &stderr
}

// printed returns what phpv doctor prints for report in look l: its stdout,
// then, after a line that says so, its stderr when it printed something.
func printed(t *testing.T, l consoletest.Look, report Report) string {
	t.Helper()

	c, stdout, stderr := commandsIn(t, l)
	if err := c.print(report); err != nil && report.Problems() == 0 {
		t.Fatalf("print(%+v) error = %v", report, err)
	}

	if stderr.Len() == 0 {
		return stdout.String()
	}

	return stdout.String() + "--- stderr ---\n" + stderr.String()
}
