package versions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/phpini"
)

// generated gives each version of patches that has a php.exe the php.ini
// that the layers of h make for it, so its PHP loads the DLLs that they turn
// on. The fake PHP has the same 30 modules built in for every version.
func generated(t *testing.T, h home.Home, patches map[string]string) {
	t.Helper()

	ini := phpini.New(h)

	for minor, patch := range patches {
		if patch == "" {
			continue
		}

		dir := filepath.Join(h.VersionsDir(), minor)
		if err := os.MkdirAll(filepath.Join(dir, "ext"), 0o750); err != nil {
			t.Fatal(err)
		}

		writeFile(t, filepath.Join(dir, "php.ini-development"), baseIni)

		if _, err := ini.Generate(t.Context(), minor, dir); err != nil {
			t.Fatalf("generate the php.ini of %s: %v", minor, err)
		}
	}
}

// listFolder returns a phpv folder with the patches of installed, the
// version active that is not empty, and the DLLs of each version in dlls.
// The global layer turns on curl, intl and mbstring, and the layer of 8.4
// turns curl off. Each version has the php.ini that its layers make.
func listFolder(t *testing.T, installed map[string]string, active string, dlls map[string][]string) home.Home {
	t.Helper()

	h := newFolder(t, installed)
	if active != "" {
		activate(t, h, active)
	}

	for minor, names := range dlls {
		withExtensions(t, h, minor, names...)
	}

	writeGlobalLayer(t, h, "[extensions]\ncurl = true\nintl = true\nmbstring = true\n")
	writeLayer(t, h, "8.4", "[extensions]\ncurl = false\n")
	generated(t, h, installed)

	return h
}

// listScene returns the setup of a golden test over listFolder.
func listScene(installed map[string]string, active string, dlls map[string][]string) func(t *testing.T) scene {
	return func(t *testing.T) scene {
		t.Helper()

		h := listFolder(t, installed, active, dlls)

		return scene{service: serviceOf(h, Options{ProductVersion: readPatch})}
	}
}

func TestCommands_ListNamesTheActiveVersionAndHowManyExtensionsEachLoads(t *testing.T) {
	t.Parallel()

	// Each version loads the 30 modules that the fake PHP has built in. 8.5
	// loads the three DLLs that the global layer turns on, and 8.4 loads only
	// mbstring: its layer turns curl off, and its build has no intl.
	setup := listScene(
		map[string]string{"8.4": "8.4.28", "8.5": "8.5.13"}, "8.5",
		map[string][]string{"8.4": {"curl", "mbstring", "zip"}, "8.5": {"curl", "intl", "mbstring", "zip"}},
	)

	assertLooks(t, setup, "list")
}

func TestCommands_ListLeavesEveryNumberOutWhenAPHPDoesNotStart(t *testing.T) {
	t.Parallel()

	// The PHP of 8.4 stops the reading that every number comes from, so no
	// version has one, and the list is whole.
	setup := func(t *testing.T) scene {
		t.Helper()

		h := listFolder(t, map[string]string{"8.4": "8.4.28", "8.5": "8.5.13"}, "8.5", map[string][]string{"8.4": {"curl"}, "8.5": {"curl"}})
		phpexectest.Refuse(t, filepath.Join(h.VersionsDir(), "8.4"), 3, "php.exe: the code execution cannot proceed")

		return scene{service: serviceOf(h, Options{ProductVersion: readPatch})}
	}

	assertEnglish(t, setup, "list")
}

func TestCommands_ListSaysWhichPHPDoesNotStartOnlyWithVerbose(t *testing.T) {
	t.Parallel()

	h := listFolder(t, map[string]string{"8.5": "8.5.13"}, "8.5", map[string][]string{"8.5": {"curl"}})
	phpexectest.Refuse(t, filepath.Join(h.VersionsDir(), "8.5"), 3, "php.exe: the code execution cannot proceed")

	service := serviceOf(h, Options{ProductVersion: readPatch})
	quiet := runCommand(t, i18n.English, service, "list")
	verbose := runCommand(t, i18n.English, service, "list", "--verbose")

	if quiet.stderr != "" || verbose.stdout != quiet.stdout || verbose.code != 0 {
		t.Errorf("phpv list = stderr %q, and with --verbose exit %d and stdout %q, want no stderr and the same list", quiet.stderr, verbose.code, verbose.stdout)
	}

	if !strings.Contains(verbose.stderr, "8.5") {
		t.Errorf("phpv list --verbose stderr = %q, want it to name the version whose PHP did not start", verbose.stderr)
	}
}

func TestCommands_ListSwitchesToTheNewestVersionWhenTheActiveOneIsTheOldest(t *testing.T) {
	t.Parallel()

	setup := listScene(
		map[string]string{"8.3": "8.3.30", "8.4": "8.4.28", "8.5": "8.5.13"}, "8.3",
		map[string][]string{"8.3": {"curl", "intl", "mbstring"}},
	)

	assertLooks(t, setup, "list")
}

func TestCommands_ListOfOneVersionHasNothingToSwitchTo(t *testing.T) {
	t.Parallel()

	assertLooks(t, listScene(map[string]string{"8.5": "8.5.13"}, "8.5", map[string][]string{"8.5": {"mbstring"}}), "list")
}

func TestCommands_ListOfNoVersionNamesHowToInstallOne(t *testing.T) {
	t.Parallel()

	assertLooks(t, listScene(nil, "", nil), "list")
}

func TestCommands_ListOfVersionsWithNoneActiveNamesTheNewestToSwitchTo(t *testing.T) {
	t.Parallel()

	// 10.0 is installed and its php.exe has no product version, so it has no
	// patch, and its PHP runs all the same.
	setup := func(t *testing.T) scene {
		t.Helper()

		h := listFolder(
			t, map[string]string{"8.4": "8.4.28", "8.5": "8.5.13", "10.0": ""}, "",
			map[string][]string{"8.4": {"mbstring"}, "8.5": {"mbstring"}},
		)

		if err := os.Link(phpexectest.Build(t), filepath.Join(h.VersionsDir(), "10.0", "php.exe")); err != nil {
			t.Fatalf("link the fake PHP as the php.exe of 10.0: %v", err)
		}

		return scene{service: serviceOf(h, Options{ProductVersion: readPatch})}
	}

	assertLooks(t, setup, "list")
}

func TestCommands_ListAllWithoutRemoteIsBadUsageThatNamesTheCommandThatWorks(t *testing.T) {
	t.Parallel()

	assertLooks(t, listScene(map[string]string{"8.5": "8.5.13"}, "8.5", nil), "list", "--all")
}

// brokenLayerFolder returns the phpv folder of listFolder where the layer of
// 8.5 is no TOML, and the path of that layer.
func brokenLayerFolder(t *testing.T) (home.Home, string) {
	t.Helper()

	h := listFolder(t, map[string]string{"8.4": "8.4.28", "8.5": "8.5.13"}, "8.5", map[string][]string{"8.5": {"curl"}})
	writeLayer(t, h, "8.5", "[extensions\n")

	layer, err := h.LayerPath("8.5")
	if err != nil {
		t.Fatal(err)
	}

	return h, layer
}

func TestCommands_ListWithABrokenLayerHasNoNumber(t *testing.T) {
	t.Parallel()

	assertLooks(t, func(t *testing.T) scene {
		t.Helper()

		h, _ := brokenLayerFolder(t)

		return scene{service: serviceOf(h, Options{ProductVersion: readPatch})}
	}, "list")
}

func TestCommands_ListWithABrokenLayerSaysWhyOnlyWithVerbose(t *testing.T) {
	t.Parallel()

	h, layer := brokenLayerFolder(t)
	service := serviceOf(h, Options{ProductVersion: readPatch})

	_, cause := phpini.ReadLayer(layer)
	if cause == nil {
		t.Fatal("ReadLayer of a broken layer = nil error")
	}

	quiet := runCommand(t, i18n.English, service, "list")
	verbose := runCommand(t, i18n.English, service, "list", "--verbose")

	if quiet.stderr != "" || verbose.stdout != quiet.stdout || verbose.code != 0 {
		t.Errorf("phpv list = stderr %q, and with --verbose exit %d and stdout %q, want no stderr and the same list", quiet.stderr, verbose.code, verbose.stdout)
	}

	if want := consoletest.Detail(cause.Error()); verbose.stderr != want {
		t.Errorf("phpv list --verbose stderr = %q, want %q", verbose.stderr, want)
	}
}

func TestCommands_ListAsJSONHasNoNumbersAndKeepsItsDocument(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13", "10.0": ""})
	activate(t, h, "8.5")
	service := serviceOf(h, Options{ProductVersion: readPatch})

	want := map[string]any{"versions": []any{
		map[string]any{"minor": "8.4", "patch": "8.4.16", "active": false},
		map[string]any{"minor": "8.5", "patch": "8.5.13", "active": true},
		map[string]any{"minor": "10.0", "patch": "", "active": false},
	}}

	got := runCommand(t, i18n.English, service, "list", "--json")
	if diff := cmp.Diff(want, decodeJSON(t, got)); diff != "" || got.stderr != "" {
		t.Errorf("phpv list --json = stderr %q, (-want +got):\n%s", got.stderr, diff)
	}

	empty := runCommand(t, i18n.English, serviceOf(newFolder(t, nil), Options{ProductVersion: readPatch}), "list", "--json")
	if diff := cmp.Diff(map[string]any{"versions": []any{}}, decodeJSON(t, empty)); diff != "" {
		t.Errorf("phpv list --json with no version (-want +got):\n%s", diff)
	}
}
