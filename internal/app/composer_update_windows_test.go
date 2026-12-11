package app_test

import (
	"path/filepath"
	"sync"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// holdOpen opens path for reading, sharing reads and writes but not
// deletes, as a Composer that runs holds its composer.phar, until the test
// ends or the function it returns is called.
func holdOpen(t *testing.T, path string) (release func()) {
	t.Helper()

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}

	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}

	release = sync.OnceFunc(func() { _ = windows.CloseHandle(handle) })
	t.Cleanup(release)

	return release
}

func TestComposerUpdate_AComposerPharInUseIsAnErrorThatKeepsTheFile(t *testing.T) {
	t.Parallel()

	m, server := updateMachine(t, versionPhar("2.10.0")...)
	before := pharOf(t, m)
	release := holdOpen(t, m.pharPath())

	file := server.URL + "/download/2.11.4/composer.phar"
	inUse := m.pharPath() + " is in use, so the new file cannot take its place: Composer may be running"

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
		failed(1, "Downloading "+file+".\nphpv: "+inUse+". Close Composer, then run the same command again.\n"))

	disarm = trapped()
	spanish := m.in("es").run(update...)

	disarm()
	assertOutput(t, update, spanish, failed(1, "Descargando "+file+".\nphpv: "+m.pharPath()+
		" está en uso, así que el archivo nuevo no puede ocupar su lugar: puede que Composer se esté ejecutando. "+
		"Cierra Composer y ejecuta el mismo comando otra vez.\n"))

	disarm = trapped()

	assertJSON(t, m, update, 1, errorJSON("composer_in_use", inUse, "Close Composer, then run the same command again"))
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
	release := holdOpen(t, m.pharPath())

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
			"phpv: " + m.pharPath() + " is in use, so the new file cannot take its place: Composer may be running.\n" +
			"phpv left Composer as it was. Run phpv composer update to try again.\n",
	})

	if got := pharOf(t, m); got != "a composer.phar of a version that phpv cannot read" {
		t.Errorf("composer.phar after phpv update with it in use = %q, want it as it was", got)
	}
}
