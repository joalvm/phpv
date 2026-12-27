package screen

import (
	"path/filepath"
	"strings"
	"testing"
)

// composerUpdating returns a machine whose Composer updates phpstan until release is
// written, and then runs then, with the driver of its screen once it has said
// a line.
func composerUpdating(t *testing.T, then ...string) (d *driver, release string) {
	t.Helper()

	m, open := globalsAnswered(t, oneBehind, "down", "down")
	release = filepath.Join(t.TempDir(), "release")
	answers(t, m, append([]string{"stdout Loading composer repositories", "wait " + release}, then...)...)

	d = driven(t, open, nil)
	d.press("u")
	d.until(func(m Model) bool { return strings.Contains(on(m), "Loading composer repositories") })

	return d, release
}

func TestComposerWork_QuitsOnceComposerHasEnded(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"q", "ctrl+c"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			d, release := composerUpdating(t, "stderr the last word", "exit 3")

			d.press(key)
			mustSay(t, d.m, "Composer está cambiando un paquete. ¿Salir cuando termine?", "Loading composer repositories")

			d.press(key, "s")
			d.until(func(m Model) bool { return m.leaving })

			if d.quit || !d.m.working() {
				t.Fatalf("the screen did not wait for Composer:\n%s", on(d.m))
			}

			writeText(t, release, "")

			// Composer got no signal: it ran to its own end.
			mustSay(t, d.until(func(Model) bool { return d.quit }), "the last word")
		})
	}
}

func TestComposerWork_StartsNoOtherChange(t *testing.T) {
	t.Parallel()

	d, release := composerUpdating(t)

	d.press("u", "x", "up", "x", "u")
	mustSay(t, d.m, "se actualiza")

	if d.m.asking() || len(d.m.work.rows) != 1 {
		t.Errorf("a second change key did something:\n%s", on(d.m))
	}

	// The text of another row is its own.
	mustSay(t, d.m, "laravel/installer: Laravel application installer.")
	mustSay(t, updated(d.m, press("down")), "Composer actualiza phpstan/phpstan con PHP 8.5.13. Lo último que dijo:")

	writeText(t, release, "")
	ran(d)
}

func TestComposerWork_WithoutAnActivePHPSaysWhy(t *testing.T) {
	t.Parallel()

	s := approvedScene()
	s.active = ""
	m := newMachine(t, spanish, s)
	writeGlobals(t, m, threeRequired, threeInstalled)

	d := driven(t, pressed(t, composerOpen(t, m, 80, 24), "down"), nil)
	d.press("u")
	after := ran(d)

	mustSay(t, after, "ERROR")

	if strings.Contains(on(after), "Composer actualiza") {
		t.Errorf("the screen says that Composer updates without PHP:\n%s", on(after))
	}
}
