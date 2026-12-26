package screen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/download"
)

// threeRequired is a composer.json of the global folder with three packages.
const threeRequired = `{"require": {"laravel/installer": "^5", "phpstan/phpstan": "^2", "friendsofphp/php-cs-fixer": "^3"}}`

// threeInstalled is the installed.json of threeRequired, with a description
// that holds escape sequences.
const threeInstalled = `{"packages": [
	{"name": "laravel/installer", "version": "v5.14.0", "description": "Laravel application installer.", "bin": ["bin/laravel"]},
	{"name": "phpstan/phpstan", "version": "2.1.31", "description": "PHPStan - static\n\u001b]0;title\u0007analysis", "bin": ["phpstan", "phpstan.phar"]},
	{"name": "friendsofphp/php-cs-fixer", "version": "v3.92.0", "bin": ["php-cs-fixer", "bin/fix"]}
]}`

// writeGlobals writes manifest as the composer.json of the global folder of m,
// and installed, when there is one, as its installed.json.
func writeGlobals(t *testing.T, m machine, manifest, installed string) {
	t.Helper()

	dir := filepath.Join(m.versionsHome.ComposerDir(), "vendor", "composer")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("create the global folder: %v", err)
	}

	writeText(t, filepath.Join(m.versionsHome.ComposerDir(), "composer.json"), manifest)

	if installed != "" {
		writeText(t, filepath.Join(dir, "installed.json"), installed)
	}
}

// composerOpen returns the screen of m on the tab Composer, once it has read
// Composer, in a terminal of width by height.
func composerOpen(t *testing.T, m machine, width, height int) Model {
	t.Helper()

	return pressed(t, m.opened(t, width, height), "4")
}

// missingScene is the machine of approvedScene without composer.phar.
func missingScene() scene {
	s := approvedScene()
	s.composer = ""

	return s
}

// phar fails when composer.phar of m is not the release want.
func phar(t *testing.T, m machine, want string) {
	t.Helper()

	got, err := os.ReadFile(m.versionsHome.ComposerPharPath())
	if err != nil || !strings.Contains(string(got), want) {
		t.Errorf("composer.phar = %q, %v, want the release %s", got, err, want)
	}
}

// composed reports that no change runs and the tab has read again what the
// change touched.
func composed(m Model) bool {
	return idle(m) && !m.composer.reading && !m.composer.stale
}

func TestComposer_ShowsTheScreenThatTheOwnerApprovedWithoutComposer(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, missingScene())
	m.options.Color = true

	// The drawing is 16 rows tall.
	consoletest.Screen(t, "screen-composer-missing", composerOpen(t, m, 80, 16).View().Content)
}

func TestComposer_TellsTheStateOfComposer(t *testing.T) {
	t.Parallel()

	behind, idleScene := approvedScene(), approvedScene()
	behind.composer = "2.10.1"
	idleScene.active = ""

	tests := []struct {
		name    string
		scene   scene
		offline bool
		want    []string
		not     []string
	}{
		{
			name: "up_to_date", scene: approvedScene(),
			want: []string{"● composer/composer           2.11.4     al día", "Composer 2.11.4 corre con PHP 8.5.13, la versión activa", "u actualiza"},
		},
		{
			name: "behind", scene: behind,
			want: []string{"2.10.1     2.11.4 disponible", "u actualiza"},
		},
		{
			name: "without_the_network", scene: approvedScene(), offline: true,
			want: []string{"● composer/composer           2.11.4", "u actualiza"},
			not:  []string{"al día", "disponible"},
		},
		{
			name: "missing_without_the_network", scene: missingScene(), offline: true,
			want: []string{"○ composer/composer", "enter instala"},
			not:  []string{"2.11.4", "se puede instalar"},
		},
		{
			name: "no_active_php", scene: idleScene,
			want: []string{"Composer está instalado, pero ninguna versión de PHP está activa."},
			not:  []string{"al día", "disponible"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, spanish, tc.scene)
			if tc.offline {
				m.site.Fail("/versions", composertest.ServerError)
			}

			open := composerOpen(t, m, 80, 20)
			mustSay(t, open, tc.want...)

			for _, text := range tc.not {
				if strings.Contains(on(open), text) {
					t.Errorf("the screen says %q:\n%s", text, on(open))
				}
			}
		})
	}
}

func TestComposer_ShowsEachGlobalPackageWithItsTextUnderTheCursor(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	writeGlobals(t, m, threeRequired, threeInstalled)

	open := composerOpen(t, m, 80, 20)
	mustSay(t, open, "3 paquetes globales", "● laravel/installer           5.14.0", "● friendsofphp/php-cs-fixer   3.92.0")

	for _, want := range []string{
		"laravel/installer: Laravel application installer. Su comando: laravel.",
		"phpstan/phpstan: PHPStan - static ]0;titleanalysis. Su comando: phpstan.",
		"friendsofphp/php-cs-fixer. Sus comandos: php-cs-fixer, fix.",
	} {
		open = pressed(t, open, "down")
		mustSay(t, open, want)

		// The row of a package has no key of its own.
		if strings.Contains(on(open), "u actualiza") {
			t.Errorf("the footer offers u on a package:\n%s", on(open))
		}
	}
}

func TestComposer_ABrokenInstalledJSONSaysWhyAndKeepsTheNames(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	writeGlobals(t, m, threeRequired, `{"packages": [`)

	open := composerOpen(t, m, 80, 24)

	mustSay(t, open, "ERROR", "no es lo que Composer 2 anota", "○ laravel/installer", "3 paquetes globales", "al día")
}

func TestComposer_EnterInstallsItAndShowsItsBar(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, missingScene())
	open := composerOpen(t, m, 80, 20)

	started, _ := open.step(press("enter"))
	m.feed.Report(download.Progress{URL: "composer.phar", Received: 48, Total: 100})

	for _, msg := range messagesOf(started.work.job.listen()) {
		started = updated(started, msg)
	}

	mustSay(t, started, "48 %")

	d := driven(t, composerOpen(t, m, 80, 20), nil)
	d.press("enter")
	after := d.until(func(n Model) bool { return d.worked && composed(n) && d.running.Load() == 0 })

	mustSay(t, after, "LISTO", "● composer/composer           2.11.4     al día")
	phar(t, m, "2.11.4")
}

func TestComposer_UUpdatesWhatIsBehindAndSaysWhenNothingIs(t *testing.T) {
	t.Parallel()

	s := approvedScene()
	s.composer = "2.10.1"
	m := newMachine(t, spanish, s)

	d := driven(t, composerOpen(t, m, 80, 24), nil)
	d.press("u")
	after := d.until(func(n Model) bool { return d.worked && composed(n) && d.running.Load() == 0 })

	mustSay(t, after, "2.11.4     al día")
	phar(t, m, "2.11.4")

	next, cmd := pressedStep(after, "u")
	if next.working() || cmd != nil {
		t.Errorf("working = %v and command = %v after u on an up to date Composer, want none", next.working(), cmd != nil)
	}

	mustSay(t, next, "Composer 2.11.4 ya está al día.")
}

func TestComposer_AnInstallThatFailsSaysItWithTheHintOfTheCommand(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, missingScene())
	open := composerOpen(t, m, 80, 24)

	// A file where the folder of Composer goes is a place that phpv cannot
	// write. The table of the screen has no row for that error, as the one of a
	// full disk, which the table of the app maps, is not in the tests of a
	// package that cannot import it.
	writeText(t, m.versionsHome.ComposerDir(), "not a folder")

	d := driven(t, open, nil)
	d.press("enter")
	after := d.until(func(n Model) bool { return d.worked && composed(n) && d.running.Load() == 0 })

	mustSay(t, after, "Algo salió mal", "Inténtalo de nuevo con phpv install composer", "○ composer/composer", "enter instala")
}

func TestComposer_QuittingWhileItInstallsStopsIt(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, missingScene())
	open := composerOpen(t, m, 80, 24)

	lock, err := m.versionsHome.Lock(t.Context())
	if err != nil {
		t.Fatalf("hold the lock as another phpv does: %v", err)
	}

	t.Cleanup(func() { _ = lock.Release() })

	d := driven(t, open, nil)
	d.press("enter", "q")
	d.until(asking)
	d.press("s")
	d.until(func(Model) bool { return d.quit })

	if _, err := os.Stat(m.versionsHome.ComposerPharPath()); !os.IsNotExist(err) {
		t.Errorf("composer.phar after the quit: error = %v, want none there", err)
	}
}

func TestComposer_ReadsAgainAfterTheActivePHPChanges(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	read := pressed(t, composerOpen(t, m, 80, 24), "1")

	d := driven(t, read, nil)
	d.press("down", "down", "enter")
	after := d.finish()

	mustSay(t, pressed(t, after, "4"), "corre con PHP 8.4.28")
}

func TestComposer_TheSearchTakesEveryKeyAndAPaste(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	writeGlobals(t, m, threeRequired, threeInstalled)

	searching := pressed(t, composerOpen(t, m, 80, 20), "/", "q", "u")
	mustSay(t, searching, "/ qu_", "enter conserva", "esc borra")

	searching = updated(pressed(t, searching, "esc", "/"), tea.PasteMsg{Content: "phpstan"})
	mustSay(t, searching, "1 de 4", "phpstan/phpstan")

	if strings.Contains(on(searching), "laravel/installer") {
		t.Errorf("the search keeps what does not match:\n%s", on(searching))
	}
}
