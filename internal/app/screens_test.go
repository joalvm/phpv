package app_test

import (
	"bytes"
	"testing"

	"github.com/joalvm/phpv/internal/app"
	"github.com/joalvm/phpv/internal/console/consoletest"
)

// assertScreen runs phpv with args in Spanish, where stdout and stderr show
// color, and compares what the user sees with the approved screen name.
func assertScreen(t *testing.T, name string, args ...string) {
	t.Helper()

	m := newMachine(t, nil).in("es")
	m.phpvVersion = "v0.3.0"

	deps := m.deps(args)

	var screen bytes.Buffer

	deps.StdoutColor, deps.StderrColor = true, true
	deps.Stdout, deps.Stderr = &screen, &screen

	app.Run(deps)
	consoletest.Screen(t, name, screen.String())
}

func TestScreen_Help(t *testing.T) {
	t.Parallel()

	assertScreen(t, "help", "help")
}

func TestScreen_Completion(t *testing.T) {
	t.Parallel()

	assertScreen(t, "completion", "completion", "--help")
}

func TestScreen_ErrorCommand(t *testing.T) {
	t.Parallel()

	assertScreen(t, "error-command", "instal", "8.3")
}
