package app_test

import (
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestComposerUpdate_AComposerPharInUseIsAnErrorThatKeepsTheFile(t *testing.T) {
	t.Parallel()

	m, server := updateMachine(t, versionPhar("2.10.0")...)
	before := pharOf(t, m)
	release := platformtest.HoldOpen(t, m.pharPath())

	file := server.URL + "/download/2.11.4/composer.phar"

	// A run that waits the two seconds of production finds composer.phar
	// free after the trap's delay and replaces it, which is the failure.
	// Each of the three runs arms the trap again, as the file stays held
	// for all of them.
	trapped := func() func() {
		return platformtest.TrapLongWaitOnTemp(filepath.Dir(m.pharPath()), release)
	}

	update := []string{"composer", "update"}
	disarm := trapped()
	english := m.run(update...)

	disarm()
	assertOutput(t, update, english,
		failed(1, "Downloading "+file+".\n"+consoletest.ErrorBlock(consoletest.Piece(m.pharPath())+" is in use, so the new file cannot take its place: Composer may be running", "Close Composer, then run the same command again")))

	disarm = trapped()
	spanish := m.in("es").run(update...)

	disarm()
	assertOutput(t, update, spanish, failed(1, "Descargando "+file+".\n"+consoletest.ErrorBlock(consoletest.Piece(m.pharPath())+
		" está en uso, así que el archivo nuevo no puede ocupar su lugar: puede que Composer se esté ejecutando",
		"Cierra Composer y ejecuta el mismo comando otra vez")))

	disarm = trapped()

	assertJSON(t, m, update, 1, errorJSON("composer_in_use", m.pharPath()+" is in use, so the new file cannot take its place: Composer may be running", "Close Composer, then run the same command again"))
	disarm()

	if got := pharOf(t, m); got != before {
		t.Errorf("composer.phar after phpv composer update with it in use = %q, want it as it was: %q", got, before)
	}
}

func TestUpdate_AComposerPharInUseOnlyWarnsAndKeepsTheFile(t *testing.T) {
	t.Parallel()

	m, phpServer, builds := outdatedMachine(t)

	composerServer := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	m.composerURL = composerServer.URL
	writePharOf(t, m, "a composer.phar of a version that phpv cannot read")
	release := platformtest.HoldOpen(t, m.pharPath())

	// The run also updates two versions of PHP, so no clock tells how long
	// it waited for composer.phar: the trap does, as in the test above.
	disarm := platformtest.TrapLongWaitOnTemp(filepath.Dir(m.pharPath()), release)
	update := []string{"update"}
	got := m.run(update...)

	disarm()
	assertOutput(t, update, got, run{
		stdout: "Updated PHP 8.4 from 8.4.15 to 8.4.16.\nUpdated PHP 8.5 from 8.5.12 to 8.5.13.\n",
		stderr: "Downloading " + phpServer.URL + builds[0].Path() + ".\n" +
			"Downloading " + phpServer.URL + builds[1].Path() + ".\n" +
			"Downloading " + composerServer.URL + "/download/2.11.4/composer.phar.\n" +
			consoletest.Explained(consoletest.Piece(m.pharPath())+" is in use, so the new file cannot take its place: Composer may be running") +
			"phpv left Composer as it was. Run phpv composer update to try again.\n",
	})

	if got := pharOf(t, m); got != "a composer.phar of a version that phpv cannot read" {
		t.Errorf("composer.phar after phpv update with it in use = %q, want it as it was", got)
	}
}
