package screen

import (
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// stalledDownloads returns what stands between the screen and the fake
// downloads.php.net: it answers everything but the zip of a build, and holds the
// request of the zip open until the screen hangs up, so an install stays in
// its download for as long as the test wants. arrived closes when the request
// of the zip comes.
func stalledDownloads(t *testing.T) (stand, <-chan struct{}) {
	t.Helper()

	arrived := make(chan struct{})

	var once sync.Once

	downloads := func(server *phpbuildtest.Server) string {
		target, err := url.Parse(server.URL)
		if err != nil {
			t.Fatalf("parse the address of the fake server: %v", err)
		}

		forward := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: target.Scheme, Host: target.Host})
		front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, ".zip") {
				forward.ServeHTTP(w, r)

				return
			}

			once.Do(func() { close(arrived) })
			<-r.Context().Done()
		}))

		t.Cleanup(func() {
			front.CloseClientConnections()
			front.Close()
		})

		return front.URL + target.Path
	}

	return stand{downloads: downloads}, arrived
}

// installing returns a driver of the screen on Versions, in the middle of the
// install of 8.6: the request of its zip is open, and the screen stops the change
// when the test ends.
func installing(t *testing.T) (*driver, machine) {
	t.Helper()

	with, arrived := stalledDownloads(t)
	m := newMachineWith(t, spanish, approvedScene(), with)
	d := driven(t, versionsOpen(t, m, 80, 24), nil)

	t.Cleanup(func() { d.m.stopWork() })

	d.press("enter")

	select {
	case <-arrived:
	case <-time.After(driveWait):
		t.Fatalf("the download of the zip never started:\n%s", on(d.m))
	}

	return d, m
}

// leftBehind lists what the phpv folder of m holds besides the installed
// versions, which is what a change that did not end well leaves.
func leftBehind(t *testing.T, m machine) []string {
	t.Helper()

	entries, err := os.ReadDir(m.versionsHome.VersionsDir())
	if err != nil {
		t.Fatalf("list the versions folder: %v", err)
	}

	var left []string

	for _, entry := range entries {
		if entry.Name() != "8.5" && entry.Name() != "8.4" {
			left = append(left, entry.Name())
		}
	}

	return left
}

// mustBeFree fails unless the lock of the phpv folder of m is free.
func mustBeFree(t *testing.T, m machine) {
	t.Helper()

	lock, err := m.versionsHome.Lock(t.Context())
	if err != nil {
		t.Errorf("the lock of the phpv folder is not free: %v", err)

		return
	}

	if err := lock.Release(); err != nil {
		t.Errorf("release the lock: %v", err)
	}
}

func TestVersions_KeysThatChangeSomethingDoNothingWhileAChangeRuns(t *testing.T) {
	t.Parallel()

	d, _ := installing(t)
	rows := d.m.work.rows

	for _, tab := range []string{"2", "3", "4", "5"} {
		d.press(tab)

		for _, name := range []string{"enter", "u", "x", "space", "delete", "ctrl+s", "/", "a"} {
			d.press(name)

			if d.m.pending() != 0 || d.m.typing() || !d.m.working() || strings.Join(d.m.work.rows, ",") != strings.Join(rows, ",") {
				t.Fatalf("after %q on tab %s: pending = %d, typing = %v, rows = %v; want the change alone and nothing that waits", name, tab, d.m.pending(), d.m.typing(), d.m.work.rows)
			}

			if asking(d.m) {
				t.Fatalf("after %q on tab %s the screen asks:\n%s", name, tab, on(d.m))
			}
		}
	}
}

func TestVersions_KeysThatMoveWorkWhileAChangeRuns(t *testing.T) {
	t.Parallel()

	d, _ := installing(t)

	for _, tab := range []string{"2", "3"} {
		d.press(tab)
		before := on(d.m)

		d.press("down")

		if on(d.m) == before {
			t.Errorf("down on tab %s moved nothing while the change runs:\n%s", tab, before)
		}
	}
}

func TestVersions_QDuringAnInstallAsksAndAYesStopsItWithNothingLeft(t *testing.T) {
	t.Parallel()

	d, m := installing(t)
	stopped := d.m.work.job

	d.press("q")
	mustSay(t, d.until(asking), "¿Salir y cancelar el cambio en curso?")

	d.press("s")
	d.until(func(Model) bool { return d.quit })

	select {
	case <-stopped.done:
	default:
		t.Error("the change still runs after the screen quit")
	}

	if stopped.ctx.Err() == nil {
		t.Error("the context of the change was not canceled")
	}

	if left := leftBehind(t, m); len(left) != 0 {
		t.Errorf("the versions folder holds %v after the change was stopped, want only the installed versions", left)
	}

	if installed, active := installedOf(t, m); strings.Join(installed, ",") != "8.4,8.5" || active != "8.5" {
		t.Errorf("installed = %v and active = %q, want 8.4 and 8.5, with 8.5 active", installed, active)
	}

	mustBeFree(t, m)

	d.m.opts.Feed.mu.Lock()
	attached := d.m.opts.Feed.job
	d.m.opts.Feed.mu.Unlock()

	if attached != nil {
		t.Error("the feed still hears the change that was stopped")
	}
}

func TestVersions_QDuringAnInstallKeepsItGoingAfterANo(t *testing.T) {
	t.Parallel()

	d, _ := installing(t)

	d.press("q", "n")

	if !d.m.working() || d.m.notice != nil {
		t.Errorf("working = %v and notice = %v after a no, want the change going and no question", d.m.working(), d.m.notice)
	}

	select {
	case <-d.m.work.job.done:
		t.Error("the change ended after a no")
	default:
	}
}

// TestVersions_ANoAfterTheStopReadsTheMachineAgain stops an install with a change
// of a layer that waits for ctrl+s, so the screen asks again and a no stays in it.
func TestVersions_ANoAfterTheStopReadsTheMachineAgain(t *testing.T) {
	t.Parallel()

	with, arrived := stalledDownloads(t)
	m := newMachineWith(t, spanish, approvedScene(), with)
	d := driven(t, pressed(t, versionsOpen(t, m, 80, 24), "3", "space", "2"), nil)

	d.press("enter")
	<-arrived

	// The install holds the lock, so the layer changes as an editor changes it.
	writeLayer(t, m.home.GlobalLayerPath(), "[extensions]\nxdebug = true\n")

	d.press("q", "s")
	d.until(func(m Model) bool { return !m.working() && asking(m) })

	mustSay(t, d.m, "cambio sin guardar?")

	d.press("n", "3")

	got := d.until(func(m Model) bool { return refreshed(m) && strings.Contains(on(m), "xdebug              on") })
	if got.pending() != 1 {
		t.Errorf("pending = %d after the no, want the change that waits for ctrl+s", got.pending())
	}
}

func TestVersions_CtrlCDuringAnInstallLeavesNothingWhenTheScreenEnds(t *testing.T) {
	t.Parallel()

	d, m := installing(t)
	stopped := d.m.work.job

	d.press("ctrl+c")
	d.until(func(Model) bool { return d.quit })

	// Run stops what still runs when the program ends, and waits for it.
	d.m.stopWork()

	select {
	case <-stopped.done:
	default:
		t.Error("the change still runs after the screen ended")
	}

	if left := leftBehind(t, m); len(left) != 0 {
		t.Errorf("the versions folder holds %v, want only the installed versions", left)
	}

	mustBeFree(t, m)
}

func TestVersions_AnInstallThatFailsAtTheChecksumSaysWhyAndLeavesTheRowsAsTheyWere(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	m.server.Fail(phpbuildtest.Build{Version: "8.6.0", Compiler: "vs17"}.Path(), phpbuildtest.WrongChecksum)

	after := changed(t, m, []string{"enter"})

	mustSay(t, after, "ERROR", "no coincide con su suma SHA-256.", "comprueba que ningún", "› ○ 8.6", "se puede instalar")

	if left := leftBehind(t, m); len(left) != 0 {
		t.Errorf("the versions folder holds %v, want only the installed versions", left)
	}
}

func TestVersions_AnInstallWhileAnotherPhpvHoldsTheFolderSaysSoAndLeavesTheRowsAsTheyWere(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())

	lock, err := m.versionsHome.Lock(t.Context())
	if err != nil {
		t.Fatalf("hold the lock as another phpv does: %v", err)
	}

	t.Cleanup(func() { _ = lock.Release() })

	after := changed(t, m, []string{"enter"})

	mustSay(t, after, "Otro phpv tiene el bloqueo", "Espera a que termine", "se puede instalar")

	if left := leftBehind(t, m); len(left) != 0 {
		t.Errorf("the versions folder holds %v, want only the installed versions", left)
	}
}

func TestVersions_AWriteThatFailsSaysItWithTheHintOfTheCommandAndLeavesTheRowsAsTheyWere(t *testing.T) {
	t.Parallel()

	s := approvedScene()
	s.composer = ""
	m := newMachine(t, spanish, s)

	// A file where the folder of Composer goes is a place that phpv cannot
	// write. The table of the screen has no row for that error, as the one of a
	// full disk, which the table of the app maps, is not in the tests of a
	// package that cannot import it.
	d := driven(t, versionsOpen(t, m, 80, 24), nil)
	writeText(t, m.versionsHome.ComposerDir(), "not a folder")

	d.press("end", "enter")

	mustSay(t, d.finish(), "Algo salió mal", "Inténtalo de nuevo con phpv composer install", "› Composer", "no instalado")
}

func TestVersions_AChangeThatEndsLetsGoOfItsContext(t *testing.T) {
	t.Parallel()

	d := driven(t, versionsOpen(t, newMachine(t, spanish, approvedScene()), 80, 24), nil)
	d.press("down", "down", "enter")

	ended := d.m.work.job
	d.finish()

	if ended.ctx.Err() == nil {
		t.Error("the context of the change that ended is still alive")
	}
}
