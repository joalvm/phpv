package versions

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestMain(m *testing.M) {
	flag.Bool("update", false, "rewrite the golden files of the tests")
	m.Run()
}

// scene is the machine that a golden run of a command runs on.
type scene struct {
	service func() (*Service, error)

	// names maps what the output holds and changes with each run, like a
	// temporary folder, to the text that a golden file holds in its place.
	names map[string]string

	// typed is what the user types at the questions: nil when stdin is no
	// terminal, so phpv asks nothing.
	typed *string
}

// serverAddress matches the address of a fake server, whose port changes with
// each run.
func serverAddress() *regexp.Regexp {
	return regexp.MustCompile(`127\.0\.0\.1:\d+`)
}

// downloadSize matches the size of a fake build, which holds a php.exe that Go
// compiles: it changes with the system and with the version of Go.
func downloadSize() *regexp.Regexp {
	return regexp.MustCompile(`[1-9]([.,])\d MB`)
}

// assertLooks runs phpv with args on a new scene in each look, and compares
// what it printed with the golden file of the look. The file holds stdout,
// and after a line that says so, stderr when it printed something and the
// exit code when it is not 0.
func assertLooks(t *testing.T, setup func(t *testing.T) scene, args ...string) {
	t.Helper()

	assertIn(t, consoletest.Looks(), setup, args...)
}

// assertEnglish is assertLooks for English without color alone, which is
// what a test reads when the case differs from the others in what it prints
// and not in how.
func assertEnglish(t *testing.T, setup func(t *testing.T) scene, args ...string) {
	t.Helper()

	assertIn(t, consoletest.Looks()[:1], setup, args...)
}

// assertIn is assertLooks over the looks that it gets.
func assertIn(t *testing.T, in []consoletest.Look, setup func(t *testing.T) scene, args ...string) {
	t.Helper()

	consoletest.EachLook(t, in, func(t *testing.T, l consoletest.Look) string {
		t.Helper()

		machine := setup(t)
		opts := console.Options{Color: l.Color, StderrColor: l.Color}

		if machine.typed != nil {
			opts.Stdin, opts.StdinIsTerminal, opts.StderrIsTerminal = strings.NewReader(*machine.typed), true, true
		}

		return printed(execute(t, l.Lang, opts, machine.service, args...), machine.names)
	})
}

// assertScreen runs phpv with args on the scene of setup, in a terminal with
// color and in Spanish, and compares what the user sees with the approved
// screen name.
func assertScreen(t *testing.T, name string, setup func(t *testing.T) scene, args ...string) {
	t.Helper()

	machine := setup(t)

	var screen bytes.Buffer

	answers := ""
	if machine.typed != nil {
		answers = *machine.typed
	}

	execute(t, "es", console.Options{
		Stdout: &screen, Stderr: &screen, Color: true, StderrColor: true,
		Stdin: consoletest.Keyboard(&screen, answers), StdinIsTerminal: true, StderrIsTerminal: true,
	}, machine.service, args...)

	consoletest.Screen(t, name, screen.String())
}

// printed returns what a run printed as a golden file holds it, with names
// in place of what changes with each run.
func printed(got commandRun, names map[string]string) string {
	var text strings.Builder

	text.WriteString(got.stdout)

	if got.stderr != "" {
		text.WriteString("--- stderr ---\n" + got.stderr)
	}

	if got.code != 0 {
		text.WriteString("--- exit code " + strconv.Itoa(got.code) + " ---\n")
	}

	result := serverAddress().ReplaceAllString(text.String(), "127.0.0.1:PORT")
	result = downloadSize().ReplaceAllString(result, "2${1}7 MB")

	for what, name := range names {
		result = strings.ReplaceAll(result, what, name)
	}

	return result
}

// withExtensions puts a DLL of each name in the ext folder of minor in the
// phpv folder of h, so the build of that version has them.
func withExtensions(t *testing.T, h home.Home, minor string, names ...string) {
	t.Helper()

	dir := filepath.Join(h.VersionsDir(), minor, "ext")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	for _, name := range names {
		platformtest.WritePE(t, filepath.Join(dir, "php_"+name+".dll"), platformtest.PE{Exports: []string{"get_module"}})
	}
}
