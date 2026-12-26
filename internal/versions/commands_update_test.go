package versions

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/platform"
)

func TestCommands_UpdatePrintsALinePerVersionOldestFirst(t *testing.T) {
	t.Parallel()

	assertEnglish(t, func(t *testing.T) scene {
		t.Helper()

		h, _, server := outdatedFolder(t, latestBuilds(t)...)

		return scene{service: installService(h, server)}
	}, "update")
}

func TestCommands_UpdateOfAPatchThatCannotBeReadNamesItsMinorVersionOnce(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": ""})
	server := phpbuildtest.NewServer(t, latestBuilds(t)...)

	got := runCommand(t, i18n.English, installService(h, server), "update", "8.5")
	if line := "8.5.13 UPDATED DONE 1 update installed."; got.code != 0 || strings.Count(got.stdout, "PHP 8.5") != 1 || !strings.Contains(collapsed(got.stdout), line) {
		t.Errorf("phpv update 8.5 of a patch that cannot be read = %+v, want exit 0, PHP 8.5 named once and %q", got, line)
	}
}

func TestCommands_UpdateAsJSONPrintsOneDocument(t *testing.T) {
	t.Parallel()

	builds := latestBuilds(t)
	h, _, server := outdatedFolder(t, builds...)

	got := runCommand(t, i18n.English, installService(h, server), "update", "--json")
	want := map[string]any{
		"versions": []any{
			map[string]any{"minor": "8.4", "from": "8.4.15", "to": "8.4.16", "status": "updated", "reason": "", "error": nil, "notices": []any{}, "repaired": false, "backup": nil, "aside_later": "",
				"source": server.URL + builds[0].Path()},
			map[string]any{"minor": "8.5", "from": "8.5.12", "to": "8.5.13", "status": "updated", "reason": "", "error": nil, "notices": []any{}, "repaired": false, "backup": nil, "aside_later": "",
				"source": server.URL + builds[1].Path()},
		},
		"vc_runtime": map[string]any{"needed": "14.40", "installed": "14.44", "enough": true, "outcome": ""},
		"composer":   map[string]any{"outcome": "absent", "from": "", "to": ""},
	}

	if diff := cmp.Diff(want, decodeJSON(t, got)); diff != "" || got.code != 0 || got.stderr != "" {
		t.Errorf("phpv update --json = exit %d, stderr %q, (-want +got):\n%s", got.code, got.stderr, diff)
	}
}

func TestCommands_UpdateTellsWhatEachNewBuildSkips(t *testing.T) {
	t.Parallel()

	// The global layer turns intl on, and no new build has php_intl.dll.
	builds := latestBuilds(t)
	h, _, server := outdatedFolder(t, builds...)
	writeGlobalLayer(t, h, "[extensions]\ncurl = true\nintl = true\n")

	got := runCommand(t, i18n.English, installService(h, server), "update")
	for _, minor := range []string{"8.4", "8.5"} {
		if line := "WARNING PHP " + minor + " skips intl, which your settings for every version turn on: its build has no php_intl.dll."; !strings.Contains(collapsed(got.stdout), line) {
			t.Errorf("phpv update with intl on printed %q, want the warning %q", got.stdout, line)
		}
	}

	h, _, server = outdatedFolder(t, builds...)
	writeGlobalLayer(t, h, "[extensions]\ncurl = true\nintl = true\n")

	got = runCommand(t, i18n.English, installService(h, server), "update", "8.5", "--json")
	intl := []any{map[string]any{"code": "missing_dll", "extension": "intl"}}
	versions := []any{map[string]any{
		"minor": "8.5", "from": "8.5.12", "to": "8.5.13", "status": "updated", "reason": "", "error": nil, "notices": intl, "repaired": false, "backup": nil, "aside_later": "",
		"source": server.URL + builds[1].Path(),
	}}

	document, _ := decodeJSON(t, got).(map[string]any)
	if diff := cmp.Diff(versions, document["versions"]); diff != "" || got.code != 0 || got.stderr != "" {
		t.Errorf("phpv update 8.5 --json with intl on = exit %d, stderr %q, versions (-want +got):\n%s", got.code, got.stderr, diff)
	}
}

// oldRuntime is a phpv folder where 8.4.15 and 8.5.12 are installed, on a
// Windows that has the VC++ runtime 14.44 while both latest builds need
// 14.50.
type oldRuntime struct {
	home    home.Home
	windows *fakeWindows

	// opts are the options of its Service, server is the downloads.php.net
	// that publishes the builds, and url the URL of the installer of the
	// runtime.
	opts   Options
	server *phpbuildtest.Server
	url    string
}

// outdatedOnOldRuntime returns the oldRuntime where downloads.php.net
// publishes builds.
func outdatedOnOldRuntime(t *testing.T, builds ...phpbuildtest.Build) oldRuntime {
	t.Helper()

	h, _, server := outdatedFolder(t, builds...)
	url, _ := installerServer(t)
	w := &fakeWindows{
		installed: platform.LinkerVersion{Major: 14, Minor: 44},
		needs:     map[string]platform.LinkerVersion{"8.4": {Major: 14, Minor: 50}, "8.5": {Major: 14, Minor: 50}},
	}

	opts := w.options(url)
	opts.Sources = phpbuild.Sources{Downloads: server.URL}

	return oldRuntime{home: h, windows: w, opts: opts, server: server, url: url}
}

func TestCommands_UpdateKeepsThePatchOfEveryVersionWhoseNewBuildNeedsARuntimeThatWindowsLacks(t *testing.T) {
	t.Parallel()

	assertEnglish(t, func(t *testing.T) scene {
		t.Helper()

		m := outdatedOnOldRuntime(t, latestBuilds(t)...)

		t.Cleanup(func() {
			if len(m.windows.runs) != 0 {
				t.Errorf("phpv update answered no ran the installer %d times, want none", len(m.windows.runs))
			}

			assertPatch(t, m.home, "8.4", "8.4.15")
			assertPatch(t, m.home, "8.5", "8.5.12")
			assertNothingLeft(t, m.home)
		})

		return scene{service: serviceOf(m.home, m.opts), typed: typed("n\n")}
	}, "update")
}

func TestCommands_UpdateAsJSONSaysWhyEveryVersionWasKept(t *testing.T) {
	t.Parallel()

	builds := latestBuilds(t)
	m := outdatedOnOldRuntime(t, builds...)

	got := runInTerminal(t, i18n.English, typed("n\n"), serviceOf(m.home, m.opts), "update", "--json")
	versions := []any{
		map[string]any{"minor": "8.4", "from": "8.4.15", "to": "8.4.16", "status": "kept", "reason": "vc_runtime_missing", "error": nil, "notices": []any{}, "repaired": false, "backup": nil, "aside_later": "",
			"source": m.server.URL + builds[0].Path()},
		map[string]any{"minor": "8.5", "from": "8.5.12", "to": "8.5.13", "status": "kept", "reason": "vc_runtime_missing", "error": nil, "notices": []any{}, "repaired": false, "backup": nil, "aside_later": "",
			"source": m.server.URL + builds[1].Path()},
	}
	vc := map[string]any{"needed": "14.50", "installed": "14.44", "enough": false, "outcome": "refused"}

	document, _ := decodeJSON(t, got).(map[string]any)
	if diff := cmp.Diff([]any{versions, vc}, []any{document["versions"], document["vc_runtime"]}); diff != "" || got.code != 1 || got.stderr != "" {
		t.Errorf("phpv update --json answered no = exit %d, stderr %q, (-want +got):\n%s", got.code, got.stderr, diff)
	}
}

func TestCommands_UpdateKeepsThePatchesInSpanishWithoutAnAnswer(t *testing.T) {
	t.Parallel()

	m := outdatedOnOldRuntime(t, latestBuilds(t)...)

	got := runCommand(t, "es", serviceOf(m.home, m.opts), "update", "8.5")
	assertTranslated(t, []string{"update", "8.5"}, got.stdout)

	line := "AVISO PHP 8.5 se queda en 8.5.12, porque su nuevo parche necesita el Visual C++ Redistributable 14.50 o posterior."
	if got.code != 1 || !strings.Contains(collapsed(got.stdout), line) {
		t.Errorf("phpv update 8.5 in Spanish with no answer = %+v, want exit 1 and %q", got, line)
	}
}

func TestCommands_UpdateAsksOnceAndInstallsTheRuntimeBeforeTheStagedPHPStarts(t *testing.T) {
	t.Parallel()

	// The oldest version updates first, so its build is the one that needs
	// the runtime.
	builds := []phpbuildtest.Build{refusingBuild(t, "8.4.16"), fakeBuild(t, "8.5.13", "", commonDLLs())}
	m := outdatedOnOldRuntime(t, builds...)
	m.windows.startAfterInstaller(t, m.home, "8.4")

	got := runCommand(t, i18n.English, serviceOf(m.home, m.opts), "update", "--yes")
	if out := collapsed(got.stdout); got.code != 0 || len(m.windows.runs) != 1 || !strings.Contains(out, "14.50 INSTALLED") || !strings.Contains(out, "DONE 2 updates installed.") {
		t.Errorf("phpv update --yes = %+v, %d installer runs, want exit 0, the runtime installed once and two updates", got, len(m.windows.runs))
	}

	assertPatch(t, m.home, "8.4", "8.4.16")
	assertPatch(t, m.home, "8.5", "8.5.13")
	assertNothingLeft(t, m.home)
}

func TestCommands_UpdateOffersNothingForVersionsThatAreUpToDate(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	activate(t, h, "8.5")

	server := phpbuildtest.NewServer(t, latestBuilds(t)...)
	url, sent := installerServer(t)
	w := &fakeWindows{
		installed: platform.LinkerVersion{Major: 14, Minor: 44},
		needs: map[string]platform.LinkerVersion{
			"8.4": {Major: 14, Minor: 40},
			"8.5": {Major: 14, Minor: 50},
		},
	}

	opts := w.options(url)
	opts.Sources = phpbuild.Sources{Downloads: server.URL}

	got := runCommand(t, "es", serviceOf(h, opts), "update")
	if line := "8.5.13 AL DÍA LISTO Todo está al día."; got.code != 0 || got.stderr != "" || !strings.Contains(collapsed(got.stdout), line) || sent.Load() != 0 {
		t.Errorf("phpv update in Spanish of versions up to date with an old runtime = %+v, %d installers sent, want %q and none", got, sent.Load(), line)
	}
}

func TestCommands_UpdateOffersNothingWhenTheRuntimeServesTheNewBuilds(t *testing.T) {
	t.Parallel()

	m := outdatedOnOldRuntime(t, latestBuilds(t)...)
	m.windows.installed = platform.LinkerVersion{Major: 14, Minor: 50}

	got := runCommand(t, i18n.English, serviceOf(m.home, m.opts), "update")
	if line := "DONE 2 updates installed."; got.code != 0 || got.stderr != "" || !strings.Contains(collapsed(got.stdout), line) || len(m.windows.runs) != 0 {
		t.Errorf("phpv update with a runtime that serves the builds = %+v, %d installer runs, want %q and none", got, len(m.windows.runs), line)
	}
}

// updateFailures returns the ways phpv update and uninstall fail.
func updateFailures() []failure {
	outdated := func(fail phpbuildtest.Failure, extra string, edited bool) func(t *testing.T) func() (*Service, error) {
		return func(t *testing.T) func() (*Service, error) {
			t.Helper()

			build := fakeBuild(t, "8.5.13", extra, commonDLLs())
			h, _, server := outdatedFolder(t, build)

			if fail != 0 {
				server.Fail(build.Path(), fail)
			}

			if edited {
				writeFile(t, filepath.Join(h.VersionsDir(), "8.5", "php.ini"), "; my own php.ini\n")
			}

			return installService(h, server)
		}
	}

	empty := func(t *testing.T) func() (*Service, error) {
		t.Helper()

		return installService(newFolder(t, nil), phpbuildtest.NewServer(t))
	}

	return []failure{
		{name: "update_not_installed", args: []string{"update", "8.3"}, service: outdated(0, "", false), code: "version_not_installed", exit: 1},
		{name: "update_no_versions", args: []string{"update"}, service: empty, code: "no_versions", exit: 1},
		{name: "update_edited", args: []string{"update"}, service: outdated(0, "", true), code: "php_ini_edited", exit: 1},
		{name: "update_server_error", args: []string{"update", "8.5"}, service: outdated(phpbuildtest.ServerError, "", false), code: "download_failed", exit: 1},
		{name: "update_wrong_checksum", args: []string{"update", "8.5"}, service: outdated(phpbuildtest.WrongChecksum, "", false),
			code: "checksum_mismatch", exit: 1},
		{name: "update_php_does_not_start", args: []string{"update", "8.5"}, service: outdated(0, "phpv_test.startup_error = broken on purpose\n", false),
			code: "php_startup_failed", exit: 1},
		{name: "update_locked", args: []string{"update"}, service: lockedFolder, code: "locked", exit: 1},
		{name: "update_patch", args: []string{"update", "8.5.13"}, service: installed, code: "version_invalid", exit: 2},
		{name: "update_two_versions", args: []string{"update", "8.4", "8.5"}, service: installed, code: "usage", exit: 2},
		{name: "uninstall_active", args: []string{"uninstall", "8.4"}, service: installed, code: "version_active", exit: 1},
		{name: "uninstall_not_installed", args: []string{"uninstall", "8.5"}, service: installed, code: "version_not_installed", exit: 1},
		{name: "uninstall_locked", args: []string{"uninstall", "8.4"}, service: lockedFolder, code: "locked", exit: 1},
		{name: "uninstall_no_version", args: []string{"uninstall"}, service: installed, code: "usage", exit: 2},
	}
}
