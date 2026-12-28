package screen

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

// pintLine is what Composer says while it installs laravel/pint.
const pintLine = "stdout   - Installing laravel/pint (v1.26.0): Extracting archive"

// fourRequired is threeRequired with laravel/pint.
const fourRequired = `{"require": {"laravel/installer": "^5", "phpstan/phpstan": "^2",` +
	` "friendsofphp/php-cs-fixer": "^3", "laravel/pint": "^1"}}`

// withPint returns threeInstalled with laravel/pint, which has commands.
func withPint(commands string) string {
	pint := `{"name": "laravel/pint", "version": "v1.26.0", "bin": [` + commands + `]},`

	return strings.Replace(threeInstalled, `[`, `[`+pint, 1)
}

// adding returns the driver of a screen whose Composer adds the first result of
// the box until release is written, once it has said a line, and then runs
// then. The keys go to the list before the box opens.
func adding(t *testing.T, then []string, keys ...string) (m machine, d *driver, release string) {
	t.Helper()

	m, _ = boxMachine(t, http.StatusOK, laravel)
	m.options.Color = true
	answers(t, m, "stdout "+oneBehind)
	open := typed(t, pressed(t, composerOpen(t, m, 80, 23), append(keys, "a")...), "laravel")

	release = filepath.Join(t.TempDir(), "release")
	answers(t, m, append([]string{pintLine, "wait " + release}, then...)...)

	d = driven(t, open, nil)
	d.press("enter")
	d.until(func(m Model) bool { return strings.Contains(on(m), "Extracting archive") })

	return m, d, release
}

// added returns the screen of d once the addition has ended and the tab has
// read again.
func added(d *driver) Model {
	d.t.Helper()

	return d.until(func(m Model) bool { return d.worked && composed(m) })
}

func TestComposerAdding_ShowsTheScreenThatTheOwnerApproved(t *testing.T) {
	t.Parallel()

	_, d, release := adding(t, nil)

	// The drawing is 19 rows tall.
	sized, _ := d.m.step(tea.WindowSizeMsg{Width: 80, Height: 19})
	consoletest.Screen(t, "screen-composer-adding", sized.View().Content)

	writeText(t, release, "")
	ran(d)
}

func TestComposerAdding_SaysTheCommandsOfWhatItAdded(t *testing.T) {
	t.Parallel()

	tests := map[string]struct{ commands, want, not string }{
		"one":  {commands: `"builds/pint"`, want: "Su comando: pint.", not: "Sus comandos"},
		"two":  {commands: `"pint", "pint-lsp"`, want: "Sus comandos: pint, pint-lsp.", not: "Su comando:"},
		"none": {commands: ``, want: "laravel/pint 1.26.0 agregado.", not: "comando"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			m, d, release := adding(t, nil)
			writeGlobals(t, m, fourRequired, withPint(tc.commands))
			answers(t, m, "stdout "+oneBehind)
			writeText(t, release, "")

			after := added(d)
			mustSay(t, after, "LISTO", "laravel/pint 1.26.0 agregado.", tc.want, "4 paquetes globales", "laravel/pint")

			if row, _ := after.composer.list.Current(); row.ID != packagePrefix+"laravel/pint" {
				t.Errorf("the cursor is on %q, want laravel/pint", row.ID)
			}

			if notice := strings.Join(after.strip.Notice.Printed, "\n"); strings.Contains(notice, tc.not) {
				t.Errorf("the message says %q:\n%s", tc.not, notice)
			}
		})
	}
}

func TestComposerAdding_TakesTheRowBackWhenComposerCannot(t *testing.T) {
	t.Parallel()

	m, d, release := adding(t, []string{"stderr Your requirements could not be resolved", "exit 2"}, "down", "down")
	before := manifestOf(t, m)
	writeText(t, release, "")

	after := added(d)
	mustSay(t, after, "ERROR", "Composer no pudo agregar laravel/pint", "3 paquetes globales")

	if row, _ := after.composer.list.Current(); row.ID != packagePrefix+"phpstan/phpstan" {
		t.Errorf("the cursor is on %q, want phpstan/phpstan", row.ID)
	}

	if strings.Contains(on(after), "○ laravel/pint") || manifestOf(t, m) != before {
		t.Errorf("laravel/pint stayed:\n%s", on(after))
	}
}

func TestComposerAdding_AsksBeforeItQuits(t *testing.T) {
	t.Parallel()

	_, d, release := adding(t, nil)
	d.press("q")
	mustSay(t, d.m, "Composer está cambiando un paquete. ¿Salir cuando termine?")

	writeText(t, release, "")
	ran(d)
}

func TestComposerAdding_GoesToTheRowOfAGlobalPackage(t *testing.T) {
	t.Parallel()

	m, _ := boxMachine(t, http.StatusOK, laravel)
	open := pressed(t, composerOpen(t, m, 80, 23), "/", "p", "h", "p", "enter", "a")
	after := pressed(t, typed(t, open, "laravel"), "down", "down", "enter")

	row, _ := after.composer.list.Current()
	if after.adding() || after.working() || row.ID != packagePrefix+"laravel/installer" {
		t.Errorf("enter on a global package left the cursor on %q:\n%s", row.ID, on(after))
	}

	mustSay(t, after, "› ● laravel/installer", "/ buscar")
}

func TestComposerAdding_AddsTheFirstGlobalPackage(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	packagistSays(t, &m, func(string) (int, string) { return http.StatusOK, laravel })
	open := typed(t, pressed(t, composerOpen(t, m, 80, 24), "a"), "laravel")

	release := filepath.Join(t.TempDir(), "release")
	answers(t, m, pintLine, "wait "+release)

	d := driven(t, open, nil)
	d.press("enter")
	d.until(func(m Model) bool { return strings.Contains(on(m), "Extracting archive") })
	mustSay(t, d.m, "› ○ laravel/pint", "se agrega")

	if strings.Contains(on(d.m), "no tienes paquetes globales") {
		t.Errorf("the screen says that there is no package while it adds one:\n%s", on(d.m))
	}

	writeGlobals(t, m, `{"require": {"laravel/pint": "^1"}}`, withPint(`"pint"`))
	writeText(t, release, "")

	mustSay(t, added(d), "laravel/pint 1.26.0 agregado.", "1 paquete global", "› ● laravel/pint")
}

func TestComposerAdding_EnterWaitsForTheAnswerOfTheText(t *testing.T) {
	t.Parallel()

	open, ticks, _ := boxOnClock(t)
	passed, searches := ticks.pass(typedOnly(open, "l"))
	old := settled(t, passed, searches[0])
	mustSay(t, old, "› laravel/pint")

	// The results of the older text still show.
	waits := typedOnly(old, "x")
	mustSay(t, waits, "› laravel/pint")

	after, cmd := waits.step(press("enter"))
	if cmd != nil || after.working() || !after.adding() {
		t.Errorf("enter before the answer: command %t, works %t, box open %t, want only the box open", cmd != nil, after.working(), after.adding())
	}
}
