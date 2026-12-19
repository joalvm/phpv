package app_test

import (
	"testing"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestUpdate_AComposerPharInUseOnlyWarnsAndKeepsTheFile(t *testing.T) {
	t.Parallel()

	m, _, _ := outdatedMachine(t)

	composerServer := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	m.composerURL = composerServer.URL
	writePharOf(t, m, "a composer.phar of a version that phpv cannot read")
	platformtest.HoldOpen(t, m.pharPath())

	update := []string{"update"}
	got := m.run(update...)

	assertShows(t, update, got, 0,
		"PHP 8.4 8.4.15 → 8.4.16 UPDATED", "PHP 8.5 8.5.12 → 8.5.13 UPDATED",
		"WARNING "+m.pharPath()+" is in use, so the new file cannot take its place: Composer may be running.",
		"→ Try again with phpv update", "DONE 2 updates installed.")

	if got := pharOf(t, m); got != "a composer.phar of a version that phpv cannot read" {
		t.Errorf("composer.phar after phpv update with it in use = %q, want it as it was", got)
	}
}

func TestUpdate_AComposerPharInUseWarnsInSpanishToo(t *testing.T) {
	t.Parallel()

	m, _, _ := outdatedMachine(t)

	composerServer := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	m.composerURL = composerServer.URL
	writePharOf(t, m, "a composer.phar of a version that phpv cannot read")
	platformtest.HoldOpen(t, m.pharPath())

	update := []string{"update"}

	assertShows(t, update, m.in("es").run(update...), 0,
		"AVISO "+m.pharPath()+" está en uso, así que el archivo nuevo no puede ocupar su lugar: puede que Composer se esté ejecutando.",
		"→ Inténtalo de nuevo con phpv update", "LISTO 2 actualizaciones instaladas.")
}
