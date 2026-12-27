package phpini

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// sixStates returns two fake versions in which the extensions of the table
// of the spec each have a state, with the php.ini of both generated:
//
//   - curl loads in both: active.
//   - gd loads in 8.5, and the layer of 8.4 turns it off: off.
//   - pdo_firebird loads in 8.5, and its DLL cannot load in 8.4: not_loaded.
//   - xdebug loads in 8.5, and the build of 8.4 has no DLL: missing.
//   - soap has its DLL in both and no layer turns it on: off.
//   - opcache is built into 8.5 and a DLL of 8.4: built_in and off.
//   - lexbor and uri are built into 8.5 alone: built_in and absent.
func sixStates(t *testing.T) (home.Home, *Service) {
	t.Helper()

	h, s := newSyncService(t, map[string]syncBuild{
		"8.4": {dlls: []string{"curl", "gd", "pdo_firebird", "soap"}, zends: []string{"opcache"}},
		"8.5": {dlls: []string{"curl", "gd", "pdo_firebird", "soap"}, zends: []string{"xdebug"}},
	})

	writeLayerFile(t, h, "", "[extensions]\ncurl = true\ngd = true\npdo_firebird = true\nxdebug = true\n")
	writeLayerFile(t, h, "8.4", "[extensions]\ngd = false\n")

	if _, err := s.refresh(t.Context(), "", false); err != nil {
		t.Fatalf("refresh error = %v", err)
	}

	// The fake PHP of 8.4 is PHP 8.4.28, which builds in neither of these.
	dir := versionFolder(t, h, "8.4")
	phpexectest.LeaveOut(t, dir, "Zend OPcache", "lexbor", "uri")
	phpexectest.CannotLoad(t, dir, "pdo_firebird")

	return h, s
}

// loadedOK runs LoadedExtensions and stops the test when it fails.
func loadedOK(t *testing.T, s *Service, version string) LoadedExtensions {
	t.Helper()

	got, err := s.LoadedExtensions(t.Context(), version)
	if err != nil {
		t.Fatalf("LoadedExtensions(%q) error = %v", version, err)
	}

	return got
}

// statesOf returns the states that the row called name has, and stops the
// test when the document has no such row.
func statesOf(t *testing.T, doc LoadedExtensions, name string) map[string]LoadState {
	t.Helper()

	for _, r := range doc.Extensions {
		if r.Name == name {
			return r.States
		}
	}

	t.Fatalf("the document has no row %q, it has %v", name, rowNames(doc))

	return nil
}

// rowNames returns the names of the rows of doc, in order.
func rowNames(doc LoadedExtensions) []string {
	names := make([]string, 0, len(doc.Extensions))
	for _, r := range doc.Extensions {
		names = append(names, r.Name)
	}

	return names
}

func TestLoadedExtensions_GivesEachNameTheFirstStateThatHolds(t *testing.T) {
	t.Parallel()

	_, s := sixStates(t)

	doc := loadedOK(t, s, "")

	tests := []struct {
		name string
		want map[string]LoadState
	}{
		{"opcache", map[string]LoadState{"8.4": LoadOff, "8.5": LoadBuiltIn}},
		{"curl", map[string]LoadState{"8.4": LoadActive, "8.5": LoadActive}},
		{"gd", map[string]LoadState{"8.4": LoadOff, "8.5": LoadActive}},
		{"pdo_firebird", map[string]LoadState{"8.4": LoadNotLoaded, "8.5": LoadActive}},
		{"xdebug", map[string]LoadState{"8.4": LoadMissing, "8.5": LoadActive}},
		{"soap", map[string]LoadState{"8.4": LoadOff, "8.5": LoadOff}},
		{"lexbor", map[string]LoadState{"8.4": LoadAbsent, "8.5": LoadBuiltIn}},
		{"uri", map[string]LoadState{"8.4": LoadAbsent, "8.5": LoadBuiltIn}},
		{"core", map[string]LoadState{"8.4": LoadBuiltIn, "8.5": LoadBuiltIn}},
	}

	for _, tt := range tests {
		if diff := cmp.Diff(tt.want, statesOf(t, doc, tt.name)); diff != "" {
			t.Errorf("the states of %s (-want +got):\n%s", tt.name, diff)
		}
	}
}

func TestLoadedExtensions_ListsEachNameOnceSortedByNameAndTheVersionsAsNumbers(t *testing.T) {
	t.Parallel()

	_, s := sixStates(t)

	doc := loadedOK(t, s, "")

	if diff := cmp.Diff([]string{"8.4", "8.5"}, doc.Versions); diff != "" {
		t.Errorf("versions (-want +got):\n%s", diff)
	}

	names := rowNames(doc)
	if !slices.IsSorted(names) {
		t.Errorf("the rows are not sorted by name: %v", names)
	}

	if len(slices.Compact(slices.Clone(names))) != len(names) {
		t.Errorf("a name has more than one row: %v", names)
	}

	for _, r := range doc.Extensions {
		for _, version := range doc.Versions {
			if _, has := r.States[version]; !has {
				t.Errorf("the row %s has no state for %s: %v", r.Name, version, r.States)
			}
		}
	}
}

func TestLoadedExtensions_CountsWhatEachVersionLoadsAndAModuleListedTwiceOnce(t *testing.T) {
	t.Parallel()

	_, s := sixStates(t)

	doc := loadedOK(t, s, "")

	// 8.4 builds in 27 modules and loads curl. 8.5 builds in 30, among them
	// Zend OPcache, which php -m lists under both its sections, and loads
	// curl, gd, pdo_firebird and xdebug.
	want := map[string]int{"8.4": 28, "8.5": 34}
	if diff := cmp.Diff(want, doc.Loaded); diff != "" {
		t.Errorf("loaded (-want +got):\n%s", diff)
	}

	for _, version := range doc.Versions {
		count := 0

		for _, r := range doc.Extensions {
			if state := r.States[version]; state == LoadBuiltIn || state == LoadActive {
				count++
			}
		}

		if count != doc.Loaded[version] {
			t.Errorf("loaded[%s] = %d, but %d rows are built in or active", version, doc.Loaded[version], count)
		}
	}
}

func TestLoadedExtensions_WithAVersionGivesThatVersionAlone(t *testing.T) {
	t.Parallel()

	_, s := sixStates(t)

	doc := loadedOK(t, s, "8.5")

	if diff := cmp.Diff([]string{"8.5"}, doc.Versions); diff != "" {
		t.Errorf("versions (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(map[string]int{"8.5": 34}, doc.Loaded); diff != "" {
		t.Errorf("loaded (-want +got):\n%s", diff)
	}

	// The names that only 8.4 has a DLL for are still rows, and 8.4 is no
	// column: 8.5 has none of them.
	if diff := cmp.Diff(map[string]LoadState{"8.5": LoadActive}, statesOf(t, doc, "curl")); diff != "" {
		t.Errorf("the states of curl (-want +got):\n%s", diff)
	}
}

func TestLoadedExtensions_AVersionThatIsNotInstalledIsTheErrorOfTheTarget(t *testing.T) {
	t.Parallel()

	_, s := sixStates(t)

	_, err := s.LoadedExtensions(t.Context(), "8.3")

	notInstalled, ok := errors.AsType[*NotInstalledError](err)
	if !ok || notInstalled.Version != "8.3" {
		t.Errorf("LoadedExtensions(8.3) error = %v, want a *NotInstalledError for 8.3", err)
	}
}

func TestLoadedExtensions_AVersionWithoutPHPIniLoadsOnlyWhatItsBuildHoldsAndRunsItsPHPOnce(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"curl", "gd"}}})
	writeLayerFile(t, h, "", "[extensions]\ncurl = true\n")

	runs := phpexectest.WatchRuns(t, versionFolder(t, h, "8.5"))

	doc := loadedOK(t, s, "")

	// curl is on in the layers and its DLL is there, but with no php.ini
	// nothing asks for it yet.
	want := map[string]LoadState{"curl": LoadOff, "gd": LoadOff, "core": LoadBuiltIn}
	for name, state := range want {
		if diff := cmp.Diff(map[string]LoadState{"8.5": state}, statesOf(t, doc, name)); diff != "" {
			t.Errorf("the states of %s (-want +got):\n%s", name, diff)
		}
	}

	if diff := cmp.Diff(map[string]int{"8.5": 30}, doc.Loaded); diff != "" {
		t.Errorf("loaded (-want +got):\n%s", diff)
	}

	if got := runs(); len(got) != 1 {
		t.Errorf("the PHP ran %d times, want 1: %q", len(got), got)
	}
}

func TestLoadedExtensions_AVersionWithoutAnExtFolderHasNoDLL(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"curl"}}})
	writeLayerFile(t, h, "", "[extensions]\ncurl = true\n")

	if err := os.RemoveAll(build{dir: versionFolder(t, h, "8.5")}.extDir()); err != nil {
		t.Fatal(err)
	}

	doc := loadedOK(t, s, "")

	if diff := cmp.Diff(map[string]LoadState{"8.5": LoadMissing}, statesOf(t, doc, "curl")); diff != "" {
		t.Errorf("the states of curl (-want +got):\n%s", diff)
	}
}

func TestLoadedExtensions_ANameOnlyALayerTurnsOnIsMissingWhereTheLayersTurnItOn(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.4": {}, "8.5": {}})
	writeLayerFile(t, h, "", "[extensions]\nghost = true\nshadow = true\nspecter = false\n")
	writeLayerFile(t, h, "8.4", "[extensions]\nshadow = false\n")
	writeLayerFile(t, h, "8.5", "[extensions]\nshadow = false\nspecter = true\n")

	doc := loadedOK(t, s, "")

	both := map[string]LoadState{"8.4": LoadMissing, "8.5": LoadMissing}
	if diff := cmp.Diff(both, statesOf(t, doc, "ghost")); diff != "" {
		t.Errorf("the states of ghost (-want +got):\n%s", diff)
	}

	// The global layer turns shadow on, and each version layer turns it off:
	// the row stays, and no version has anything to say about it.
	gone := map[string]LoadState{"8.4": LoadAbsent, "8.5": LoadAbsent}
	if diff := cmp.Diff(gone, statesOf(t, doc, "shadow")); diff != "" {
		t.Errorf("the states of shadow (-want +got):\n%s", diff)
	}

	// Only the layer of 8.5 turns specter on, over a global layer that turns
	// it off. No build has its DLL, so 8.4 has nothing to say about it.
	want := map[string]LoadState{"8.4": LoadAbsent, "8.5": LoadMissing}
	if diff := cmp.Diff(want, statesOf(t, doc, "specter")); diff != "" {
		t.Errorf("the states of specter (-want +got):\n%s", diff)
	}
}

func TestLoadedExtensions_ANameNoLayerTurnsOnAndNoBuildHasIsNoRow(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.5": {}})
	writeLayerFile(t, h, "", "[extensions]\nghost = false\n")

	doc := loadedOK(t, s, "")

	if slices.Contains(rowNames(doc), "ghost") {
		t.Errorf("a name that only a layer turns off has a row: %v", rowNames(doc))
	}
}

func TestLoadedExtensions_ReadsAModuleAsTheNameOfItsDLL(t *testing.T) {
	t.Parallel()

	_, s := newSyncService(t, map[string]syncBuild{"8.5": {builtIn: []string{"Zend Test", "redis"}}})

	doc := loadedOK(t, s, "")

	for _, name := range []string{"zend-test", "redis", "opcache"} {
		if diff := cmp.Diff(map[string]LoadState{"8.5": LoadBuiltIn}, statesOf(t, doc, name)); diff != "" {
			t.Errorf("the states of %s (-want +got):\n%s", name, diff)
		}
	}

	if slices.Contains(rowNames(doc), "Zend OPcache") {
		t.Errorf("a row keeps the name that php -m prints: %v", rowNames(doc))
	}
}

func TestLoadedExtensions_SortsTheVersionsAsNumbers(t *testing.T) {
	t.Parallel()

	_, s := newSyncService(t, map[string]syncBuild{"8.10": {}, "8.9": {}, "8.5": {}})

	doc := loadedOK(t, s, "")

	if diff := cmp.Diff([]string{"8.5", "8.9", "8.10"}, doc.Versions); diff != "" {
		t.Errorf("versions (-want +got):\n%s", diff)
	}
}

func TestLoadedExtensions_APHPThatDoesNotStartIsAPHPErrorWithItsVersionAndNoDocument(t *testing.T) {
	t.Parallel()

	h, s := sixStates(t)
	phpexectest.Refuse(t, versionFolder(t, h, "8.5"), 3, "php.exe: the code execution cannot proceed")

	doc, err := s.LoadedExtensions(t.Context(), "")

	phpErr, ok := errors.AsType[*PHPError](err)
	if !ok || phpErr.Version != "8.5" {
		t.Fatalf("LoadedExtensions error = %v, want a *PHPError for 8.5", err)
	}

	if diff := cmp.Diff(LoadedExtensions{}, doc); diff != "" {
		t.Errorf("the document of a PHP that does not start (-want +got):\n%s", diff)
	}
}

func TestLoadedExtensions_WithNoVersionHasNoVersionNoRowAndRunsNoPHP(t *testing.T) {
	t.Parallel()

	h := home.New(t.TempDir(), home.Options{LockWait: testLockWait})
	s := New(h)

	doc := loadedOK(t, s, "")

	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}

	if got, want := string(data), `{"versions":[],"loaded":{},"extensions":[],"notices":[]}`; got != want {
		t.Errorf("the document of no version = %s, want %s", got, want)
	}
}

func TestLoadedExtensions_ItsDocumentIsJSONWithTheStatesAsWords(t *testing.T) {
	t.Parallel()

	_, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd"}}})

	data, err := json.Marshal(loadedOK(t, s, ""))
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{`"versions":["8.5"]`, `"loaded":{"8.5":30}`, `{"name":"gd","states":{"8.5":"off"},"set_by":{"8.5":"base"},"global":null}`, `"states":{"8.5":"built_in"}`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("the document lacks %s: %s", want, data)
		}
	}
}

func TestLoadedExtensions_SaysWhoSetEachExtension(t *testing.T) {
	t.Parallel()

	h, s := sixStates(t)
	writeLayerFile(t, h, "8.5", "[extensions]\ngd = true\nsoap = true\n")

	doc := loadedOK(t, s, "")

	tests := []struct {
		name   string
		setBy  map[string]string
		global *bool
	}{
		{name: "curl", setBy: map[string]string{"8.4": SettingFromGlobal, "8.5": SettingFromGlobal}, global: new(true)},
		{name: "gd", setBy: map[string]string{"8.4": SettingFromVersion, "8.5": SettingFromVersion}, global: new(true)},
		{name: "soap", setBy: map[string]string{"8.4": SettingFromBase, "8.5": SettingFromVersion}},
		{name: "opcache", setBy: map[string]string{"8.4": SettingFromBase, "8.5": SettingFromBase}},
	}

	for _, tc := range tests {
		i := slices.IndexFunc(doc.Extensions, func(r LoadedRow) bool { return r.Name == tc.name })
		if i < 0 {
			t.Fatalf("LoadedExtensions() has no row of %s", tc.name)
		}

		row := doc.Extensions[i]
		if diff := cmp.Diff(tc.setBy, row.SetBy); diff != "" {
			t.Errorf("LoadedExtensions(), set_by of %s (-want +got):\n%s", tc.name, diff)
		}

		if diff := cmp.Diff(tc.global, row.Global); diff != "" {
			t.Errorf("LoadedExtensions(), global of %s (-want +got):\n%s", tc.name, diff)
		}
	}
}
