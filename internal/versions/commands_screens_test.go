package versions

import (
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/i18n"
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

// drawnList returns the setup of the screen list: 8.5 and 8.4 installed with
// 8.5 active, and layers that turn on nine DLLs. 8.5 has them all, so it loads
// them and the 30 modules that the fake PHP has built in, which are the 39 of
// the drawing, and 8.4 has four of them, so it loads 34.
func drawnList(t *testing.T) scene {
	t.Helper()

	installed := map[string]string{"8.4": "8.4.28", "8.5": "8.5.13"}
	names := []string{"curl", "fileinfo", "gd", "intl", "mbstring", "openssl", "pdo_mysql", "sodium", "zip"}

	h := newFolder(t, installed)
	activate(t, h, "8.5")
	withExtensions(t, h, "8.5", names...)
	withExtensions(t, h, "8.4", names[:4]...)
	writeGlobalLayer(t, h, "[extensions]\n"+strings.Join(names, " = true\n")+" = true\n")
	generated(t, h, installed)

	return scene{service: serviceOf(h, Options{ProductVersion: readPatch})}
}

func TestScreens_List(t *testing.T) {
	t.Parallel()

	assertScreen(t, "list", drawnList, "list")
}

func TestScreens_ListCountsWhatEachPHPLoads(t *testing.T) {
	t.Parallel()

	// The screen test compares no number, so this reads them.
	got := runCommand(t, i18n.English, drawnList(t).service, "list")
	for _, want := range []string{"39 active extensions", "34 active extensions"} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("phpv list = %q, want it to hold %q", got.stdout, want)
		}
	}
}

func TestScreens_ListRemote(t *testing.T) {
	t.Parallel()

	installed := map[string]string{"8.4": "8.4.28", "8.5": "8.5.13"}

	assertScreen(t, "list-remote", remoteScene(publishedUpTo86(), supportedUpTo82(), installed, "8.5"), "list", "--remote")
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
