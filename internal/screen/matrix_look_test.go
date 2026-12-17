package screen

import (
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

func TestExtensions_ShowsTheScreenThatTheOwnerApproved(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, extensionsScene())
	m.options.Color = true

	consoletest.Screen(t, "screen-extensions", m.opened(t, 80, 22).View().Content)
}

func TestExtensions_ShowsTheScreenOfAChangeThatTheOwnerApproved(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, extensionsScene())
	m.options.Color = true

	consoletest.Screen(t, "screen-extensions-changed", pressed(t, m.opened(t, 80, 22), "down", "down", "space").View().Content)
}

func TestSettings_ShowsTheScreenThatTheOwnerApproved(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, extensionsScene())
	m.options.Color = true

	consoletest.Screen(t, "screen-settings", settingsOpen(t, m, 80, 17).View().Content)
}
