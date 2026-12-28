package app_test

import (
	"strings"
	"testing"
)

// alternateScreen is what a window writes to draw on the alternate screen.
const alternateScreen = "\x1b[?1049h"

// syncMachine returns a machine with PHP 8.5 active and a project that asks for
// it alone.
func syncMachine(t *testing.T) machine {
	t.Helper()

	m := extMachine(t)
	m.succeed(t, "use", "8.5")
	m.writeProject(t, map[string]string{"composer.json": `{"name": "acme/shop", "require": {"php": "^8.5"}}`})

	return m
}

func TestSync_OnTwoTerminalsOpensTheWindowAndLeavesTheStateOfTheProject(t *testing.T) {
	t.Parallel()

	s := syncMachine(t).openScreen(t, false, "sync")
	s.waitFor("v change PHP")

	got := s.quit()

	if got.code != 0 || !strings.Contains(got.stdout, "The project has everything it asks for.") {
		t.Errorf("phpv sync in its window = exit %d, stdout %q, want exit 0 and the state of the project", got.code, got.stdout)
	}
}

func TestSync_WithoutAWindowPrintsAndAsksNothing(t *testing.T) {
	t.Parallel()

	m := syncMachine(t)

	tests := []struct {
		name string
		term terminals
		args []string
	}{
		{"stdin_is_not_a_terminal", terminals{stdout: true}, []string{"sync"}},
		{"stdout_is_not_a_terminal", terminals{stdin: true}, []string{"sync"}},
		{"neither_is_a_terminal", terminals{}, []string{"sync"}},
		{"yes", both(), []string{"sync", "--yes"}},
		{"json", both(), []string{"sync", "--json"}},
		{"check", both(), []string{"sync", "--check"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := m.runOn(test.term, test.args...)
			if got.code != 0 || strings.Contains(got.stdout, alternateScreen) {
				t.Errorf("phpv %v = %+v, want exit 0 and no window", test.args, got)
			}
		})
	}
}
