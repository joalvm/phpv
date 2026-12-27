package screen

import (
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpini"
)

// brokenLayer is a layer file that phpv cannot read.
const brokenLayer = "[extensions\n"

func TestFailedRead_OfTheLayersLeavesTheOtherTabsWorking(t *testing.T) {
	t.Parallel()

	for _, tab := range []Tab{Versions, Extensions, Settings, Composer, Diagnosis} {
		m := newMachine(t, spanish, approvedScene())
		writeLayer(t, m.home.GlobalLayerPath(), brokenLayer)

		m.openOn = tab

		open := m.opened(t, 80, 24)
		if _, cmd := open.step(press("q")); !quits(cmd) {
			t.Fatalf("the screen that opens on tab %d does not quit with q", tab)
		}

		mustSay(t, pressed(t, open, "1"), "● 8.5")
		mustSay(t, pressed(t, open, "5"), "Terminal")
	}
}

func TestFailedRead_OfTheLayersIsInTheirTabsUntilTheyCanBeRead(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	writeLayer(t, m.home.GlobalLayerPath(), brokenLayer)

	m.openOn = Versions
	open := m.opened(t, 80, 24)

	mustSay(t, pressed(t, open, "2"), "ERROR", "global.toml")
	mustSay(t, pressed(t, open, "3"), "ERROR", "global.toml")

	// No key that changes does anything, and the screen quits with no question.
	if got := pressed(t, open, "2", "space", "ctrl+s"); got.working() || got.pending() != 0 {
		t.Errorf("working = %v and pending = %d with no layers, want nothing", got.working(), got.pending())
	}

	failed := pressed(t, open, "2")
	writeLayer(t, m.home.GlobalLayerPath(), "[extensions]\nxdebug = true\n")

	mustSay(t, pressed(t, failed, "1", "2", "/", "x", "d", "enter"), "xdebug", "en todas")
}

func TestFailedRead_OfTheVersionsIsInItsTabUntilTheyCanBeRead(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())

	reading, _ := m.opened(t, 80, 24).step(press("1"))
	failed := updated(reading, overviewMsg{read: reading.versions.read, err: &phpini.LayerError{Path: "global.toml", Err: phpini.ErrSyntax}})

	mustSay(t, failed, "ERROR", "global.toml")
	mustSay(t, pressed(t, failed, "2", "1"), "● 8.5")
}

func TestFailedRead_OfThePublishedVersionsIsSaidAfterTheResultOfTheChange(t *testing.T) {
	t.Parallel()

	var down atomic.Bool

	with := stand{downloads: func(server *phpbuildtest.Server) string {
		target, err := url.Parse(server.URL)
		if err != nil {
			t.Fatalf("parse the address of the fake server: %v", err)
		}

		forward := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: target.Scheme, Host: target.Host})
		front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if down.Load() {
				w.WriteHeader(http.StatusNotFound)

				return
			}

			forward.ServeHTTP(w, r)
		}))
		t.Cleanup(front.Close)

		return front.URL + target.Path
	}}

	d := driven(t, versionsOpen(t, newMachineWith(t, spanish, approvedScene(), with), 80, 24), nil)

	down.Store(true)
	d.press("down", "down", "enter")
	mustSay(t, d.finish(), "PHP 8.4.28 es la versión activa.")

	d.press("up")
	mustSay(t, d.m, "ERROR", "No se pudo descargar")
}
