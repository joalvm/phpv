package screen

import (
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/i18n"
)

// versionsOpen returns the screen of m on the tab Versions, once it has read
// the versions, in a terminal of width by height.
func versionsOpen(t *testing.T, m machine, width, height int) Model {
	t.Helper()

	return pressed(t, m.opened(t, width, height), "1")
}

func TestVersions_ShowsTheScreenThatTheOwnerApproved(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	m.options.Color = true

	onIt := pressed(t, versionsOpen(t, m, 80, 21), "down", "down")

	consoletest.Screen(t, "screen-versions", onIt.View().Content)
}

// The READMEs show the screen that the owner approved, in their language.
func TestVersions_IsThePictureOfTheREADMEs(t *testing.T) {
	t.Parallel()

	for name, lang := range map[string]i18n.Lang{"screen.en": i18n.English, "screen.es": spanish} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, lang, approvedScene())
			m.options.Color = true

			onIt := pressed(t, versionsOpen(t, m, 80, 21), "down", "down")

			consoletest.Picture(t, name, onIt.View().Content)
		})
	}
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

	for _, msg := range messagesOf(started.work.Change.Listen()) {
		started = updated(started, msg)
	}

	consoletest.Screen(t, "screen-versions-installing", started.View().Content)
}

func TestVersions_AsksBeforeItRemovesAVersion(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	m.options.Color = true

	asked := pressed(t, versionsOpen(t, m, 80, 22), "down", "down", "x")

	consoletest.Screen(t, "screen-versions-remove", asked.View().Content)
}

func TestVersions_ShowsTheVersionsBehindAndTheDamagedOne(t *testing.T) {
	t.Parallel()

	s := approvedScene()
	s.installed = map[string]string{"8.5": "8.5.13", "8.4": "8.4.28", "8.3": "8.3.36"}
	s.published[1].patch, s.published[2].patch = "8.5.14", "8.4.29"

	m := newMachine(t, spanish, s)
	m.options.Color = true
	unpack(t, m, "8.4")

	onIt := pressed(t, versionsOpen(t, m, 80, 21), "down", "down")

	consoletest.Screen(t, "screen-versions-behind", onIt.View().Content)
}
