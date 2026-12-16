package versions

import (
	"testing"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// supportedUpTo82 is the support document of the approved screens: PHP 8.4 and
// newer have full support, 8.2 and 8.3 get security fixes, and older versions
// have none.
func supportedUpTo82() map[string]string {
	return map[string]string{
		"7.0": "eol", "7.2": "eol", "7.3": "eol", "7.4": "eol", "8.0": "eol", "8.1": "eol",
		"8.2": "security", "8.3": "security", "8.4": "stable", "8.5": "stable", "8.6": "stable",
	}
}

// publishedUpTo86 is what downloads.php.net publishes in the approved screens.
func publishedUpTo86() []phpbuildtest.Build {
	return []phpbuildtest.Build{
		{Version: "7.0.33", Compiler: "vc14", Archived: true},
		{Version: "7.2.34", Compiler: "vc15", Archived: true},
		{Version: "7.3.33", Compiler: "vc15", Archived: true},
		{Version: "7.4.33", Compiler: "vc15", Archived: true},
		{Version: "8.0.30", Compiler: "vs16", Archived: true},
		{Version: "8.1.34", Compiler: "vs16"},
		{Version: "8.2.36", Compiler: "vs16"},
		{Version: "8.3.37", Compiler: "vs16"},
		{Version: "8.4.28", Compiler: "vs17"},
		{Version: "8.5.13", Compiler: "vs17"},
		{Version: "8.6.0", Compiler: "vs17"},
	}
}

func TestScreens_List(t *testing.T) {
	t.Parallel()

	names := []string{"curl", "intl", "mbstring"}

	assertScreen(t, "list", listScene(map[string]string{"8.4": "8.4.28", "8.5": "8.5.13"}, "8.5", map[string][]string{"8.4": names, "8.5": names}), "list")
}

func TestScreens_ListRemote(t *testing.T) {
	t.Parallel()

	installed := map[string]string{"8.4": "8.4.28", "8.5": "8.5.13"}

	assertScreen(t, "list-remote", remoteScene(publishedUpTo86(), supportedUpTo82(), installed, "8.5"), "list", "--remote")
}

func TestScreens_Update(t *testing.T) {
	t.Parallel()

	assertScreen(t, "update", func(t *testing.T) scene {
		t.Helper()

		h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.12"})
		activate(t, h, "8.5")
		installedComposer(t, h, "2.11.4")

		site := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})

		return scene{service: updatingService(t, h, site)}
	}, "update")
}

func TestScreens_Uninstall(t *testing.T) {
	t.Parallel()

	assertScreen(t, "uninstall", uninstallSceneWithLayer, "uninstall", "8.4")
}

func TestScreens_ErrorOfUse(t *testing.T) {
	t.Parallel()

	assertScreen(t, "error-use", uninstallScene, "use", "8.3")
}

func TestScreens_ErrorOfInstall(t *testing.T) {
	t.Parallel()

	assertScreen(t, "error-install", remoteScene(publishedUpTo86(), supportedUpTo82(), map[string]string{"8.5": "8.5.13"}, "8.5"), "install", "8.7")
}
