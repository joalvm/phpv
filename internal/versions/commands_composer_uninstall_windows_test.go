package versions

import (
	"os"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestCommands_UninstallComposerThatRunsStopsWithOneAndKeepsComposerWhole(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	installComposer(t, h, threePackages)

	// A Composer that runs holds composer.phar open, and Windows refuses to
	// rename the folder that holds it.
	release := platformtest.HoldOpen(t, h.ComposerPharPath())

	service := serviceOf(h, Options{ProductVersion: readPatch})

	english := runCommand(t, i18n.English, service, "uninstall", "composer", "--json")
	if body := decodeError(t, english); english.code != 1 || body.Code != "composer_running" || !strings.Contains(body.Hint, "phpv uninstall composer") {
		t.Errorf("phpv uninstall composer while Composer runs = exit %d, error %+v, want exit 1, composer_running and the hint to run it again", english.code, body)
	}

	spanish := runCommand(t, "es", service, "uninstall", "composer")
	if spanish.code != 1 || !strings.Contains(spanish.stderr, "No se pudo eliminar Composer") || spanish.stdout != "" {
		t.Errorf("phpv uninstall composer while Composer runs in Spanish = exit %d, stdout %q, stderr %q, want exit 1 and the error in Spanish", spanish.code, spanish.stdout, spanish.stderr)
	}

	assertInPlace(t, h.ComposerPharPath(), h.LauncherPath(), h.LauncherVersionPath())

	// Once Composer ends, the same command goes through.
	release()

	if got := runCommand(t, i18n.English, service, "uninstall", "composer"); got.code != 0 || !strings.Contains(got.stdout, "Composer removed, with its 3 global packages.") {
		t.Errorf("phpv uninstall composer once Composer ended = exit %d, stdout %q, stderr %q, want exit 0 and its 3 global packages", got.code, got.stdout, got.stderr)
	}
}

// assertInPlace fails for each path that is missing.
func assertInPlace(t *testing.T, paths ...string) {
	t.Helper()

	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s after a refused phpv uninstall composer: %v, want it in place", path, err)
		}
	}
}
