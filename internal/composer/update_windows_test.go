package composer

import (
	"errors"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestUpdate_AComposerPharInUseKeepsItsFileAndSaysSo(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)
	h := newHome(t)

	linkPHP(t, h, "")

	before := writeScriptPhar(t, h, versionLines("2.10.0")...)
	release := platformtest.HoldOpen(t, h.ComposerPharPath())

	_, err := newService(h, server.URL).Update(t.Context(), (&announced{}).call)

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
	platformtest.HoldOpen(t, h.ComposerPharPath())

	service := serviceOf(h, server.URL)
	english := runCommand(t, i18n.English, service, "composer", "update", "--json")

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
