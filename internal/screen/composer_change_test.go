package screen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

// oneMajor says that phpstan has a version that composer.json does not ask
// for.
const oneMajor = `{"installed": [{"name": "phpstan/phpstan", "latest": "3.0.0", "latest-status": "update-possible"}]}`

// globalsAnswered returns a machine with threeInstalled, and its screen on the
// tab Composer once Composer answered document, after the keys.
func globalsAnswered(t *testing.T, document string, keys ...string) (machine, Model) {
	t.Helper()

	m := newMachine(t, spanish, approvedScene())
	m.options.Color = true
	writeGlobals(t, m, threeRequired, threeInstalled)
	answers(t, m, "stdout "+document)

	return m, pressed(t, composerOpen(t, m, 80, 18), keys...)
}

// ran returns the screen of d once the change that it started has ended.
func ran(d *driver) Model {
	d.t.Helper()

	return d.until(func(m Model) bool { return d.worked && idle(m) })
}

// manifestOf returns the composer.json of the global folder of m.
func manifestOf(t *testing.T, m machine) string {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(m.versionsHome.ComposerDir(), "composer.json"))
	if err != nil {
		t.Fatalf("read the composer.json of the global folder: %v", err)
	}

	return string(content)
}

func TestComposerChange_ShowsTheScreenThatTheOwnerApprovedWhileItUpdates(t *testing.T) {
	t.Parallel()

	m, open := globalsAnswered(t, oneBehind, "down", "down")
	release := filepath.Join(t.TempDir(), "release")
	answers(t, m, "stdout - Upgrading phpstan/phpstan (2.1.31 => 2.1.32): Extracting archive", "wait "+release)

	d := driven(t, open, nil)
	d.press("u")
	working := d.until(func(m Model) bool { return strings.Contains(on(m), "Extracting archive") })

	consoletest.Screen(t, "screen-composer-updating", working.View().Content)

	writeText(t, release, "")
	ran(d)
}

func TestComposerChange_ShowsTheScreenThatTheOwnerApprovedBeforeItRemovesComposer(t *testing.T) {
	t.Parallel()

	_, open := globalsAnswered(t, oneBehind, "x")

	consoletest.Screen(t, "screen-composer-remove", open.View().Content)
}

// updateQuestion is what u asks on phpstan when Composer says oneMajor.
const updateQuestion = "¿Actualizar phpstan/phpstan de 2.1.31 a 3.0.0? composer.json pide hoy"

func TestComposerChange_RunsUpdateOrRequireByWhatComposerJSONAsks(t *testing.T) {
	t.Parallel()

	const (
		update  = "composer global update phpstan/phpstan --with-dependencies"
		require = "composer global require phpstan/phpstan --with-dependencies"
	)

	tests := []struct {
		name     string
		document string
		keys     []string
		want     string
	}{
		{name: "fits", document: oneBehind, keys: []string{"u"}, want: update},
		{name: "unknown", document: "no list", keys: []string{"u"}, want: update},
		{name: "beyond", document: oneMajor, keys: []string{"u", "s"}, want: require},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, open := globalsAnswered(t, tc.document, "down", "down")
			before := manifestOf(t, m)
			writeText(t, m.versionsHome.ComposerPharPath(), "stderr it broke\nexit 1\n")

			d := driven(t, open, nil)
			d.press(tc.keys...)

			mustSay(t, ran(d), "ERROR", "Composer no pudo actualizar phpstan/phpstan: it broke", tc.want)

			if got := manifestOf(t, m); got != before {
				t.Errorf("composer.json after a failed update = %q, want %q", got, before)
			}
		})
	}
}

func TestComposerChange_AsksBeforeAVersionThatComposerJSONDoesNotAskFor(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"n", "esc"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			_, open := globalsAnswered(t, oneMajor, "down", "down", "u")
			mustSay(t, open, updateQuestion)

			if after := pressed(t, open, key); after.working() || after.asking() {
				t.Errorf("%s started a change or left the question:\n%s", key, on(after))
			}
		})
	}
}

func TestComposerChange_SaysThatAPackageIsUpToDate(t *testing.T) {
	t.Parallel()

	_, open := globalsAnswered(t, threeCurrent, "down", "down", "u")

	mustSay(t, open, "LISTO", "phpstan/phpstan 2.1.31 ya está al día.")

	if open.working() {
		t.Error("u on an up to date package started a change")
	}
}

func TestComposerChange_TellsTheVersionsOfAnUpdate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		installed string
		want      string
	}{
		{
			name:      "newer",
			installed: strings.Replace(threeInstalled, "2.1.31", "2.1.32", 1),
			want:      "phpstan/phpstan actualizado de 2.1.31 a 2.1.32.",
		},
		{name: "kept", installed: threeInstalled, want: "phpstan/phpstan sigue en 2.1.31: Composer no encontró"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, open := globalsAnswered(t, oneBehind, "down", "down")
			release := filepath.Join(t.TempDir(), "release")
			answers(t, m, "stdout started", "wait "+release)

			d := driven(t, open, nil)
			d.press("u")
			d.until(func(m Model) bool { return strings.Contains(on(m), "started") })
			writeText(t, filepath.Join(m.versionsHome.ComposerDir(), "vendor", "composer", "installed.json"), tc.installed)
			writeText(t, release, "")

			mustSay(t, ran(d), tc.want)
		})
	}
}

func TestComposerChange_AsksBeforeItRemovesAPackage(t *testing.T) {
	t.Parallel()

	const one = `{"require": {"prueba/lib": "^1.0"}}`

	tests := []struct {
		name      string
		installed string
		question  string
	}{
		{
			name:      "with_commands",
			installed: `{"packages": [{"name": "prueba/lib", "version": "1.0.0", "bin": ["a", "b"]}]}`,
			question:  "¿Eliminar prueba/lib? Se van también sus comandos a, b.",
		},
		{
			name:      "without_commands",
			installed: `{"packages": [{"name": "prueba/lib", "version": "1.0.0"}]}`,
			question:  "¿Eliminar prueba/lib?   s sí",
		},
		{name: "gone", installed: `{"packages": []}`, question: "¿Eliminar prueba/lib?   s sí"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, spanish, approvedScene())
			writeGlobals(t, m, one, tc.installed)

			open := pressed(t, composerOpen(t, m, 80, 20), "down", "x")
			mustSay(t, open, tc.question)

			release := filepath.Join(t.TempDir(), "release")
			answers(t, m, "wait "+release)

			d := driven(t, open, nil)
			d.press("s")
			d.until(func(m Model) bool { return d.worked })
			mustSay(t, d.m, "se elimina", "Composer elimina prueba/lib con PHP 8.5.13.")
			writeGlobals(t, m, `{"require": {}}`, `{"packages": []}`)
			writeText(t, release, "")

			mustSay(t, ran(d), "LISTO", "prueba/lib eliminado.")
			d.until(func(m Model) bool { return strings.Contains(on(m), "ninguno todavía") })
		})
	}
}

func TestComposerChange_RemovesComposerAndSaysWhatItKept(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		credentials bool
	}{{name: "without_credentials"}, {name: "with_credentials", credentials: true}}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, spanish, approvedScene())
			writeGlobals(t, m, threeRequired, threeInstalled)

			if tc.credentials {
				writeText(t, filepath.Join(m.versionsHome.ComposerDir(), "auth.json"), "{}")
			}

			d := driven(t, pressed(t, composerOpen(t, m, 80, 24), "x"), nil)
			d.press("s")
			after := ran(d)

			mustSay(t, after, "LISTO", "Composer eliminado, con sus 3 paquetes globales.", "phpv install composer")

			if kept := strings.Contains(on(after), `composer\auth.json`); kept != tc.credentials {
				t.Errorf("the notice tells of auth.json = %v, want %v:\n%s", kept, tc.credentials, on(after))
			}
		})
	}
}
