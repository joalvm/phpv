package app_test

import (
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/joalvm/phpv/internal/composer/composertest"
)

// holdOpen opens path for reading, sharing reads and writes but not
// deletes, as a Composer that runs holds its composer.phar, until the test
// ends.
func holdOpen(t *testing.T, path string) {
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

	t.Cleanup(sync.OnceFunc(func() { _ = windows.CloseHandle(handle) }))
}

func TestComposerUpdate_AComposerPharInUseIsAnErrorThatKeepsTheFile(t *testing.T) {
	t.Parallel()

	m, server := updateMachine(t, versionPhar("2.10.0")...)
	before := pharOf(t, m)
	holdOpen(t, m.pharPath())

	start := time.Now()
	file := server.URL + "/download/2.11.4/composer.phar"
	inUse := m.pharPath() + " is in use, so the new file cannot take its place: Composer may be running"

	update := []string{"composer", "update"}
	assertOutput(t, update, m.run(update...),
		failed(1, "Downloading "+file+".\nphpv: "+inUse+". Close Composer, then run the same command again.\n"))
	assertOutput(t, update, m.in("es").run(update...), failed(1, "Descargando "+file+".\nphpv: "+m.pharPath()+
		" está en uso, así que el archivo nuevo no puede ocupar su lugar: puede que Composer se esté ejecutando. "+
		"Cierra Composer y ejecuta el mismo comando otra vez.\n"))
	assertJSON(t, m, update, 1, errorJSON("composer_in_use", inUse, "Close Composer, then run the same command again"))
	assertWithinBusyWait(t, start, "three runs of phpv composer update with composer.phar in use")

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
	holdOpen(t, m.pharPath())

	// The run also updates two versions of PHP, so its time says nothing
	// of the wait for composer.phar: the test above holds that wait to
	// milliseconds.
	update := []string{"update"}
	assertOutput(t, update, m.run(update...), run{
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
