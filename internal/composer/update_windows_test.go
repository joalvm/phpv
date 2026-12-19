package composer

import (
	"errors"
	"testing"

	"github.com/joalvm/phpv/internal/composer/composertest"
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
