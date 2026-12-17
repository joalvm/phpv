package screen

import (
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/download"
)

func TestProject_ShowsTheScreenThatTheOwnerApproved(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, projectScene())
	m.options.Color = true

	consoletest.Screen(t, "screen-project", projectOpen(t, m, 80, 22).View().Content)
}

func TestProject_ShowsTheChoiceOfPHPThatItOpensWithV(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, projectScene())
	m.options.Color = true

	consoletest.Screen(t, "screen-project-php", pressed(t, projectOpen(t, m, 80, 18), "v").View().Content)
}

func TestProject_ShowsThePHPThatInstallsWithItsBar(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, projectScene())
	m.options.Color = true

	// The change runs in the background: the screen has started it, and the
	// test, which is the download, tells how far it is.
	started, _ := pressed(t, projectOpen(t, m, 80, 18), "v").step(press("enter"))
	m.feed.Report(download.Progress{URL: "php-8.3.37-nts-Win32-vs17-x64.zip", Received: 56, Total: 100})

	for _, msg := range messagesOf(started.work.job.listen()) {
		started = updated(started, msg)
	}

	consoletest.Screen(t, "screen-project-installing", started.View().Content)
}

func TestProject_ShowsWhatTheMarkedExtensionsTurnedOn(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, projectScene())
	m.options.Color = true

	d := driven(t, projectOpen(t, m, 80, 24), nil)

	d.press("enter")

	consoletest.Screen(t, "screen-project-applied", d.afterProject().View().Content)
}

// afterProject waits until a change has run and ended and everything that shows
// what it touched, the tab Project among them, has read again.
func (d *driver) afterProject() Model {
	d.t.Helper()

	return d.until(func(m Model) bool {
		return d.worked && idle(m) && !m.project.reading && !m.project.stale && d.running.Load() == 0
	})
}
