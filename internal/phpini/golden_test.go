package phpini

import (
	"strconv"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

// scene is the machine that a golden run of a command runs on.
type scene struct {
	service *Service

	// project is the working folder of the run: the folder of a Composer
	// project, or "" for none.
	project string

	// names maps what the output holds and changes with each run, like a
	// temporary folder, to the text that a golden file holds in its place.
	names map[string]string
}

// steppedScene returns a scene on the service of newTestService whose php.ini
// takes 100 ms to start with each time, after it ran the commands of before.
func steppedScene(t *testing.T, before ...[]string) scene {
	t.Helper()

	h, s := newTestService(t)

	for _, args := range before {
		if got := runCommand(t, "en", s, args...); got.code != 0 {
			t.Fatalf("phpv %v = %+v, want exit 0", args, got)
		}
	}

	return scene{service: s.WithClock(steppingClock()), names: map[string]string{h.Root(): "<home>"}}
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

		return printed(runIn(t, l, machine.project, machine.service, args...), machine.names)
	})
}

// assertScreen runs phpv with args on the scene of setup, in a terminal with
// color and in Spanish, and compares what the user sees with the approved
// screen name.
func assertScreen(t *testing.T, name string, setup func(t *testing.T) scene, args ...string) {
	t.Helper()

	machine := setup(t)
	got := runIn(t, consoletest.Look{Lang: "es", Color: true}, machine.project, machine.service, args...)

	// A screen has the path of a layer as Windows writes it.
	consoletest.Screen(t, name, strings.ReplaceAll(got.stdout+got.stderr, "config/", `config\`))
}

// printed returns what a run printed as a golden file holds it, with names
// in place of what changes with each run, and every path with the slashes of
// Linux, so the file reads the same on every system.
func printed(got commandRun, names map[string]string) string {
	var text strings.Builder

	text.WriteString(got.stdout)

	if got.stderr != "" {
		text.WriteString("--- stderr ---\n" + got.stderr)
	}

	if got.code != 0 {
		text.WriteString("--- exit code " + strconv.Itoa(got.code) + " ---\n")
	}

	result := text.String()
	for what, name := range names {
		result = strings.ReplaceAll(result, what, name)
	}

	// ToSlash leaves the backslashes of a Windows path on another system.
	return strings.ReplaceAll(result, `\`, "/")
}
