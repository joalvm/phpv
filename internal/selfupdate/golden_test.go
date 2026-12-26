package selfupdate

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

// The screen of an update prints the version of the release and the one that
// ran it.
func TestScreen_SelfUpdate(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.3.0", "v0.4.0").withLauncher(t, "v0.3.0")
	service := func() (*Service, error) { return New(testClient(), u.opts), nil }

	got := execute(t, "es", console.Options{Color: true, StderrColor: true}, service, "self-update")

	consoletest.Screen(t, "self-update", got.stdout+got.stderr)
}

// assertLooks runs phpv with args on a new Service in each look, and compares
// what it printed with the golden file of the look. The file holds stdout,
// and after a line that says so, stderr when it printed something and the
// exit code when it is not 0.
func assertLooks(t *testing.T, setup func(t *testing.T) func() (*Service, error), args ...string) {
	t.Helper()

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, l consoletest.Look) string {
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
