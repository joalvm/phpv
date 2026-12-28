package phpini

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// unableToLoad returns the line that the fake PHP prints for an extension=
// line whose library it cannot load: the line of PHP, with the folder that
// phpv writes as extension_dir and the message of Windows.
func unableToLoad(library string) string {
	missing := " (The specified module could not be found)"

	return "Warning: PHP Startup: Unable to load dynamic library '" + library + "' (tried: " +
		filepath.Join("ext", library) + missing + ", " + filepath.Join("ext", "php_"+library+".dll") + missing + ") in Unknown on line 0"
}

// notLoadedIn returns the want of NotLoaded for library, which PHP names as
// the php.ini writes it, php_<name>.dll, in each of minors.
func notLoadedIn(name string, minors ...string) []NotLoadedExtension {
	var left []NotLoadedExtension

	for _, minor := range minors {
		left = append(left, NotLoadedExtension{Name: name, Version: minor, Reason: unableToLoad("php_" + name + ".dll")})
	}

	return left
}

func TestSyncExtensions_LeavesOutTheNameThatPHPCannotLoadAndTurnsOnTheRest(t *testing.T) {
	t.Parallel()

	all := []string{"gd", "intl", "redis"}
	h, s := newSyncService(t, map[string]syncBuild{
		"8.4": {dlls: all},
		"8.5": {dlls: all, cannotLoad: []string{"redis"}},
	})
	checks := watchChecks(t, h, "8.4", "8.5")

	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: all})

	want := nothingToSync("8.5")
	want.Changed = []ChangedName{changedExtension("gd", "on"), changedExtension("intl", "on")}
	want.Versions = regenerated("8.5")
	want.NotLoaded = notLoadedIn("redis", "8.5")

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(gd intl redis) with redis failing (-want +got):\n%s", diff)
	}

	if layer := string(readFile(t, filepath.Join(h.ConfigDir(), "8.5.toml"))); layer != "[extensions]\ngd = true\nintl = true\n" {
		t.Errorf("layer of 8.5 = %q, want gd and intl on, and redis left out", layer)
	}

	ini := string(readFile(t, iniPath(t, h, "8.5")))
	if !strings.Contains(ini, "\nextension=php_gd.dll\n") || !strings.Contains(ini, "\nextension=php_intl.dll\n") || strings.Contains(ini, "redis") {
		t.Errorf("php.ini of 8.5 = %q, want gd and intl on and no redis", ini)
	}

	assertNoTempFiles(t, versionFolder(t, h, "8.5"))

	if diff := cmp.Diff(map[string]int{"8.5": 2}, checks()); diff != "" {
		t.Errorf("startup checks, one that names redis and one without it (-want +got):\n%s", diff)
	}
}

func TestSyncExtensions_LeavesOutEveryNameThatFailsWithinThreeChecks(t *testing.T) {
	t.Parallel()

	all := []string{"gd", "intl", "redis"}
	h, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: all, cannotLoad: []string{"redis", "intl"}}})
	checks := watchChecks(t, h, "8.5")

	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: all})

	want := append(notLoadedIn("intl", "8.5"), notLoadedIn("redis", "8.5")...)
	if diff := cmp.Diff(want, got.NotLoaded); diff != "" {
		t.Errorf("SyncExtensions(gd intl redis) with intl and redis failing, not loaded, sorted by name (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]ChangedName{changedExtension("gd", "on")}, got.Changed); diff != "" {
		t.Errorf("SyncExtensions(gd intl redis) with intl and redis failing, changed (-want +got):\n%s", diff)
	}

	if n := checks()["8.5"]; n > 3 {
		t.Errorf("startup checks = %d, want no more than 3 for two names that fail", n)
	}
}

func TestSyncExtensions_LeavesOutAZendExtensionThatFailsToLoad(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd"}, zends: []string{"xdebug"}, cannotLoad: []string{"xdebug"}}})

	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: []string{"gd", "xdebug"}})

	library := filepath.Join("ext", "php_xdebug.dll")
	reason := "Warning: Failed loading Zend extension 'php_xdebug.dll' (tried: " + library +
		" (The specified module could not be found), " + filepath.Join("ext", "php_php_xdebug.dll.dll") +
		" (The specified module could not be found)) in Unknown on line 0"

	if diff := cmp.Diff([]NotLoadedExtension{{Name: "xdebug", Version: "8.5", Reason: reason}}, got.NotLoaded); diff != "" {
		t.Errorf("SyncExtensions(gd xdebug) with xdebug failing as a Zend extension, not loaded (-want +got):\n%s", diff)
	}

	if layer := string(readFile(t, filepath.Join(h.ConfigDir(), "8.5.toml"))); layer != "[extensions]\ngd = true\n" {
		t.Errorf("layer of 8.5 = %q, want only gd on", layer)
	}
}

func TestSyncExtensions_WritesNothingWhenEveryNameFailsToLoad(t *testing.T) {
	t.Parallel()

	both := []string{"intl", "redis"}
	h, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: both, cannotLoad: both}})
	checks := watchChecks(t, h, "8.5")
	before := snapshot(t, h.Root())

	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: both})

	want := nothingToSync("8.5")
	want.NotLoaded = append(notLoadedIn("intl", "8.5"), notLoadedIn("redis", "8.5")...)

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(intl redis) with both failing (-want +got):\n%s", diff)
	}

	assertNothingWritten(t, h, before)

	if n := checks()["8.5"]; n > 3 {
		t.Errorf("startup checks = %d, want no more than 3", n)
	}
}

func TestSyncExtensions_AnExtensionThatWasOnBeforeAndFailsStopsTheCommand(t *testing.T) {
	t.Parallel()

	both := []string{"gd", "intl"}
	h, s := newSyncService(t, map[string]syncBuild{"8.4": {dlls: both}, "8.5": {dlls: both}})
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))

	// gd is on in the layer and in both php.ini files, and now 8.4 cannot load it.
	phpexectest.CannotLoad(t, versionFolder(t, h, "8.4"), "gd")

	before := snapshot(t, h.Root())

	_, err := s.SyncExtensions(t.Context(), SyncRequest{Version: "8.4", Names: both})

	check, ok := errors.AsType[*CheckError](err)
	if !ok || check.Version != "8.4" || !slices.Contains(check.Err.Lines, unableToLoad("php_gd.dll")) {
		t.Errorf("SyncExtensions(gd intl) with gd on and failing in 8.4 error = %v, want the *CheckError of 8.4 with the line of gd", err)
	}

	assertNothingWritten(t, h, before)
}

// TestSyncExtensions_AnOldFailureStopsTheCommandWhenNoNameIsLeftToTurnOn
// leaves out redis, the one name that the run turns on: what PHP says besides
// must reach the user, though no round is left that starts PHP.
func TestSyncExtensions_AnOldFailureStopsTheCommandWhenNoNameIsLeftToTurnOn(t *testing.T) {
	t.Parallel()

	both := []string{"gd", "redis"}
	h, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: both, cannotLoad: []string{"redis"}}})
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))
	phpexectest.CannotLoad(t, versionFolder(t, h, "8.5"), "gd")

	before := snapshot(t, h.Root())

	_, err := s.SyncExtensions(t.Context(), SyncRequest{Version: "8.5", Names: both})

	check, ok := errors.AsType[*CheckError](err)
	if !ok || !slices.Contains(check.Err.Lines, unableToLoad("php_gd.dll")) {
		t.Errorf("SyncExtensions(gd redis) with redis failing, and gd on and failing, error = %v, want the *CheckError with the line of gd", err)
	}

	assertNothingWritten(t, h, before)
}

func TestSyncExtensions_AWarningThatNamesNoLibraryStopsTheCommand(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.4": {dlls: []string{"gd"}}, "8.5": {dlls: []string{"gd"}}})
	putLayer(t, filepath.Join(h.ConfigDir(), "8.4.toml"), "[settings]\n\"phpv_test.startup_error\" = \"broken on purpose\"\n")

	before := snapshot(t, h.Root())

	_, err := s.SyncExtensions(t.Context(), SyncRequest{Version: "8.4", Names: []string{"gd"}})

	check, ok := errors.AsType[*CheckError](err)
	if !ok || check.Version != "8.4" || !strings.Contains(strings.Join(check.Err.Lines, "\n"), "broken on purpose") {
		t.Errorf("SyncExtensions(gd) with a warning in 8.4 that names no library error = %v, want the *CheckError of 8.4", err)
	}

	assertNothingWritten(t, h, before)
}

func TestSyncExtensions_AnotherProblemStopsTheCommandOnceANameIsLeftOut(t *testing.T) {
	t.Parallel()

	both := []string{"gd", "redis"}
	h, s := newSyncService(t, map[string]syncBuild{
		"8.4": {dlls: both, cannotLoad: []string{"redis"}},
		"8.5": {dlls: both},
	})
	putLayer(t, filepath.Join(h.ConfigDir(), "8.4.toml"), "[settings]\n\"phpv_test.startup_error\" = \"broken on purpose\"\n")

	before := snapshot(t, h.Root())

	_, err := s.SyncExtensions(t.Context(), SyncRequest{Version: "8.4", Names: both})

	check, ok := errors.AsType[*CheckError](err)
	if !ok || check.Version != "8.4" || !strings.Contains(strings.Join(check.Err.Lines, "\n"), "broken on purpose") {
		t.Errorf("SyncExtensions(gd redis) with redis failing and a warning that names no library error = %v, want the *CheckError of 8.4 for the warning", err)
	}

	assertNothingWritten(t, h, before)
}

func TestApplyChanges_LeavesOutWhatPHPCannotLoadAndSavesTheRest(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd", "intl"}, cannotLoad: []string{"intl"}}})
	change := Change{Version: "8.5", Edits: []Edit{
		TurnExtension{Name: "gd", On: true},
		TurnExtension{Name: "intl", On: true},
		SetSetting{Directive: "memory_limit", Value: "512M"},
	}}

	got := applyOK(t, s, change, ApplyOptions{LeaveNotLoaded: true})

	if diff := cmp.Diff(notLoadedIn("intl", "8.5"), got.NotLoaded); diff != "" {
		t.Errorf("ApplyChanges(gd intl memory_limit) with intl failing, not loaded (-want +got):\n%s", diff)
	}

	want := "[extensions]\ngd = true\n\n[settings]\nmemory_limit = \"512M\"\n"
	if layer := string(readFile(t, filepath.Join(h.ConfigDir(), "8.5.toml"))); layer != want {
		t.Errorf("layer of 8.5 = %q, want %q", layer, want)
	}
}

func TestApplyChanges_SavesNothingWhenPHPRefusesASetting(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd", "intl"}, cannotLoad: []string{"intl"}}})
	before := snapshot(t, h.Root())
	change := Change{Version: "8.5", Edits: []Edit{
		TurnExtension{Name: "gd", On: true},
		TurnExtension{Name: "intl", On: true},
		SetSetting{Directive: "phpv_test.startup_error", Value: "broken on purpose"},
	}}

	_, err := s.ApplyChanges(t.Context(), []Change{change}, ApplyOptions{LeaveNotLoaded: true})
	if err == nil {
		t.Error("ApplyChanges with a setting that PHP refuses, error = nil")
	}

	assertNothingWritten(t, h, before)
}
