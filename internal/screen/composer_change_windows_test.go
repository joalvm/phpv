package screen

import (
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestComposerChange_AComposerThatRunsElsewhereStays(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	writeGlobals(t, m, threeRequired, threeInstalled)
	open := composerOpen(t, m, 80, 24)

	// Another terminal runs Composer, which holds composer.phar open.
	release := platformtest.HoldOpen(t, m.versionsHome.ComposerPharPath())
	defer release()

	d := driven(t, pressed(t, open, "x"), nil)
	d.press("s")

	mustSay(t, ran(d), "ERROR", "Composer")

	if present, err := m.versionsHome.HasComposer(); err != nil || !present {
		t.Errorf("HasComposer() after a refused removal = %v, %v, want true", present, err)
	}
}
