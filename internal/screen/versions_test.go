package screen

import (
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/download"
)

// versionsOpen returns the screen of m on the tab Versions, once it has read
// the versions, in a terminal of width by height.
func versionsOpen(t *testing.T, m machine, width, height int) Model {
	t.Helper()

	return pressed(t, m.opened(t, width, height), "2")
}

func TestVersions_ShowsTheScreenThatTheOwnerApproved(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	m.options.Color = true

	consoletest.Screen(t, "screen-versions", versionsOpen(t, m, 80, 21).View().Content)
}

func TestVersions_ShowsTheVersionThatInstallsWithItsBar(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	m.options.Color = true

	open := versionsOpen(t, m, 80, 21)

	// The change runs in the background: the screen has started it, and the
	// test, which is the download, tells how far it is.
	started, _ := open.step(press("enter"))
	m.feed.Report(download.Progress{URL: "php-8.6.0-nts-Win32-vs17-x64.zip", Received: 48, Total: 100})

	for _, msg := range messagesOf(started.work.job.listen()) {
		started = updated(started, msg)
	}

	consoletest.Screen(t, "screen-versions-installing", started.View().Content)
}

func TestVersions_AsksBeforeItRemovesAVersion(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	m.options.Color = true

	asked := pressed(t, versionsOpen(t, m, 80, 22), "down", "down", "x")

	consoletest.Screen(t, "screen-versions-remove", onWindows(asked.View().Content))
}
