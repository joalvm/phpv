package composer

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/i18n"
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

func TestUpdate_AComposerPharInUseKeepsItsFileAndSaysSo(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)
	h := newHome(t)

	linkPHP(t, h, "")

	before := writeScriptPhar(t, h, versionLines("2.10.0")...)
	release := holdOpen(t, h.ComposerPharPath())

	// An update that waits the two seconds of production finds
	// composer.phar free after the trap's delay and replaces it, which is
	// the failure.
	disarm := platformtest.TrapLongWaitOnTemp(h.ComposerDir(), release)
	_, err := newService(h, server.URL).Update(t.Context(), (&announced{}).call)

	disarm()

	if inUse, ok := errors.AsType[*inUseError](err); !ok || inUse.path != h.ComposerPharPath() {
		t.Fatalf("Update() with composer.phar held open error = %v, want an *inUseError of %s", err, h.ComposerPharPath())
	}

	if _, isDownload := errors.AsType[*downloadError](err); isDownload {
		t.Errorf("Update() with composer.phar held open error = %v, want no *downloadError: the download went well", err)
	}

	assertOnlyThePhar(t, h, before)

	// Once Composer ends, the same update goes through.
	release()

	got, err := newService(h, server.URL).Update(t.Context(), (&announced{}).call)
	if err != nil || !got.Updated {
		t.Fatalf("Update() once composer.phar is free = %+v, %v, want it updated", got, err)
	}

	assertOnlyThePhar(t, h, string(stableReleases()[1].Content()))
}

func TestCommands_UpdateReportsAComposerPharInUseAsAnErrorToCloseComposer(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)
	h := newHome(t)

	linkPHP(t, h, "")

	before := writeScriptPhar(t, h, versionLines("2.10.0")...)
	release := holdOpen(t, h.ComposerPharPath())

	service := serviceOf(h, server.URL)
	disarm := platformtest.TrapLongWaitOnTemp(h.ComposerDir(), release)
	english := runCommand(t, i18n.English, service, "composer", "update", "--json")

	disarm()

	got := decodeError(t, english)

	if got.Code != "composer_in_use" || english.code != 1 || got.Message == "" || got.Hint != "Close Composer, then run the same command again" {
		t.Errorf("phpv composer update --json with composer.phar held open = exit %d, error %+v, want exit 1, code composer_in_use, and the hint to close Composer", english.code, got)
	}

	if want := h.ComposerPharPath() + " is in use, so the new file cannot take its place: Composer may be running"; got.Message != want {
		t.Errorf("phpv composer update --json with composer.phar held open: message = %q, want %q", got.Message, want)
	}

	spanish := runCommand(t, "es", service, "composer", "update")
	if spanish.code != 1 || !strings.Contains(spanish.stderr, " está en uso") || !strings.Contains(spanish.stderr, "Cierra Composer") {
		t.Errorf("phpv composer update in Spanish with composer.phar held open = %+v, want exit 1 and the error in Spanish", spanish)
	}

	assertTexts(t, "composer_in_use", got.Message, got.Hint, spanish.stderr)
	assertOnlyThePhar(t, h, before)
}
