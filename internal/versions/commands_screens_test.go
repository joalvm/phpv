package versions

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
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

func TestScreens_Current(t *testing.T) {
	t.Parallel()

	assertScreen(t, "current", drawnList, "current")
}

// datedUpTo82 is supportedUpTo82 with the day that each support ends, as the
// screen list-remote draws it.
func datedUpTo82() []phpbuildtest.Branch {
	const lastDay = "-12-31T00:00:00+00:00"

	branches := []phpbuildtest.Branch{
		{Branch: "8.6", State: "stable", ActiveSupportEnd: "2028" + lastDay},
		{Branch: "8.5", State: "stable", ActiveSupportEnd: "2027" + lastDay},
		{Branch: "8.4", State: "stable", ActiveSupportEnd: "2026" + lastDay},
		{Branch: "8.3", State: "security", SecuritySupportEnd: "2027" + lastDay},
		{Branch: "8.2", State: "security", SecuritySupportEnd: "2026" + lastDay},
	}

	for _, minor := range []string{"7.1", "7.2", "7.3", "7.4", "8.0", "8.1"} {
		branches = append(branches, phpbuildtest.Branch{Branch: minor, State: "eol", SecuritySupportEnd: "2025" + lastDay})
	}

	return branches
}

// drawnRemote returns the setup of the screen list-remote: the versions of
// publishedUpTo86 from 7.1 on, with 8.5 active and 8.4 installed.
func drawnRemote() func(t *testing.T) scene {
	builds := publishedUpTo86()
	builds[0] = phpbuildtest.Build{Version: "7.1.33", Compiler: "vc14", Archived: true}
	installed := map[string]string{"8.4": "8.4.28", "8.5": "8.5.13"}

	return datedScene(builds, datedUpTo82(), installed, "8.5")
}

func TestScreens_ListRemote(t *testing.T) {
	t.Parallel()

	assertScreen(t, "list-remote", drawnRemote(), "list", "--remote")
}

func TestScreens_ListRemoteDatesEachSupportAndNamesTheNewestToInstall(t *testing.T) {
	t.Parallel()

	// The screen test compares no number, so this reads them.
	got := collapsed(runCommand(t, "es", drawnRemote()(t).service, "list", "--remote").stdout)
	for _, want := range []string{
		"soporte completo hasta 2028-12-31", "soporte completo hasta 2027-12-31 ACTIVA",
		"solo seguridad hasta 2026-12-31", "7.1 7.1.33", "Instalar: phpv install 8.6",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("phpv list --remote = %q, want it to hold %q", got, want)
		}
	}
}

func TestScreens_ListRemoteFitsTheWindow(t *testing.T) {
	t.Parallel()

	for _, columns := range []int{50, 80, 160} {
		t.Run(strconv.Itoa(columns), func(t *testing.T) {
			t.Parallel()

			var screen bytes.Buffer

			execute(t, "es", console.Options{
				Stdout: &screen, Stderr: &screen, Width: func() int { return columns },
			}, drawnRemote()(t).service, "list", "--remote")

			got := consoletest.Shown(screen.String())
			assertWraps(t, got, columns)

			for _, want := range []string{"2028-12-31", "ACTIVA", "INSTALADA", "phpv install 8.6"} {
				if !strings.Contains(got, want) {
					t.Errorf("phpv list --remote in %d columns = %q, want %q", columns, got, want)
				}
			}
		})
	}
}

// assertWraps fails for a line of got that is wider than columns, but for a
// leader line whose texts leave no room, which grows past the window with two
// dots so that no text of it is cut.
func assertWraps(t *testing.T, got string, columns int) {
	t.Helper()

	for line := range strings.SplitSeq(got, "\n") {
		if utf8.RuneCountInString(line) > columns && !strings.Contains(line, " .. ") {
			t.Errorf("a window of %d columns got a line of %d: %q", columns, utf8.RuneCountInString(line), line)
		}
	}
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
