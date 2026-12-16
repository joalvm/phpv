package versions

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
)

// uninstallScene is the setup of a golden test of phpv uninstall 8.4, over a
// phpv folder where 8.5 is active and 8.4 has no layer file.
func uninstallScene(t *testing.T) scene {
	t.Helper()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	activate(t, h, "8.5")

	return scene{service: serviceOf(h, Options{ProductVersion: readPatch})}
}

// uninstallSceneWithLayer is uninstallScene where 8.4 has a layer file.
func uninstallSceneWithLayer(t *testing.T) scene {
	t.Helper()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	activate(t, h, "8.5")
	writeLayer(t, h, "8.4", "[settings]\nmemory_limit = \"512M\"\n")

	return scene{service: serviceOf(h, Options{ProductVersion: readPatch})}
}

func TestCommands_UninstallSaysWhereTheSettingsOfTheVersionStay(t *testing.T) {
	t.Parallel()

	assertLooks(t, uninstallSceneWithLayer, "uninstall", "8.4")
}

func TestCommands_UninstallOfAVersionWithoutALayerSaysNothingOfSettings(t *testing.T) {
	t.Parallel()

	assertLooks(t, uninstallScene, "uninstall", "8.4")
}

func TestCommands_UninstallAsJSONKeepsItsDocument(t *testing.T) {
	t.Parallel()

	got := runCommand(t, i18n.English, uninstallSceneWithLayer(t).service, "uninstall", "8.4", "--json")

	want := map[string]any{"minor": "8.4", "removed": true}
	if diff := cmp.Diff(want, decodeJSON(t, got)); diff != "" || got.stderr != "" || got.code != 0 {
		t.Errorf("phpv uninstall 8.4 --json = exit %d, stderr %q, (-want +got):\n%s", got.code, got.stderr, diff)
	}
}

func TestCommands_UninstallOfAVersionThatIsNotThereNamesTheList(t *testing.T) {
	t.Parallel()

	got := runCommand(t, i18n.English, uninstallScene(t).service, "uninstall", "8.3")
	if want := consoletest.ErrorBlock("PHP 8.3 is not installed", "See the installed ones with `phpv list`"); got.code != 1 || got.stderr != want {
		t.Errorf("phpv uninstall 8.3 with no PHP 8.3 = exit %d, stderr %q, want exit 1 and %q", got.code, got.stderr, want)
	}
}
