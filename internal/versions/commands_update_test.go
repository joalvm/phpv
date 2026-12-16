package versions

import (
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/platform"
)

func TestCommands_UpdatePrintsALinePerVersion(t *testing.T) {
	t.Parallel()

	builds := latestBuilds(t)
	h, _, server := outdatedFolder(t, builds...)
	service := installService(h, server)

	got := runCommand(t, i18n.English, service, "update")
	want := commandRun{
		stdout: "Updated PHP 8.4 from 8.4.15 to 8.4.16.\nUpdated PHP 8.5 from 8.5.12 to 8.5.13.\n",
		stderr: "Downloading " + server.URL + builds[0].Path() + ".\nDownloading " + server.URL + builds[1].Path() + ".\n",
	}

	if got != want {
		t.Errorf("phpv update = %+v, want %+v", got, want)
	}

	got = runCommand(t, "es", service, "update")
	if want := (commandRun{stdout: "PHP 8.4 está al día: 8.4.16.\nPHP 8.5 está al día: 8.5.13.\n"}); got != want {
		t.Errorf("phpv update in Spanish of versions up to date = %+v, want %+v", got, want)
	}
}

func TestCommands_UpdateOfAPatchThatCannotBeReadNamesItsMinorVersionOnce(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": ""})
	server := phpbuildtest.NewServer(t, latestBuilds(t)...)

	got := runCommand(t, i18n.English, installService(h, server), "update", "8.5")
	if got.code != 0 || got.stdout != "Updated PHP 8.5 to 8.5.13.\n" {
		t.Errorf("phpv update 8.5 of a patch that cannot be read = %+v, want %q", got, "Updated PHP 8.5 to 8.5.13.\n")
	}
}

func TestCommands_UpdateAsJSONPrintsOneDocument(t *testing.T) {
	t.Parallel()

	builds := latestBuilds(t)
	h, _, server := outdatedFolder(t, builds...)

	got := runCommand(t, i18n.English, installService(h, server), "update", "--json")
	want := map[string]any{
		"versions": []any{
			map[string]any{"minor": "8.4", "from": "8.4.15", "to": "8.4.16", "status": "updated", "reason": "", "error": nil, "notices": []any{}, "aside_later": "",
				"source": server.URL + builds[0].Path()},
			map[string]any{"minor": "8.5", "from": "8.5.12", "to": "8.5.13", "status": "updated", "reason": "", "error": nil, "notices": []any{}, "aside_later": "",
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
	want := commandRun{
		stdout: "Updated PHP 8.4 from 8.4.15 to 8.4.16.\nUpdated PHP 8.5 from 8.5.12 to 8.5.13.\n",
		stderr: "Downloading " + server.URL + builds[0].Path() + ".\nDownloading " + server.URL + builds[1].Path() + ".\n" +
			"PHP 8.4 skips intl, which the global layer turns on: its build has no php_intl.dll.\n" +
			"PHP 8.5 skips intl, which the global layer turns on: its build has no php_intl.dll.\n",
	}

	if got != want {
		t.Errorf("phpv update with intl on = %+v, want %+v", got, want)
	}

	h, _, server = outdatedFolder(t, builds...)
	writeGlobalLayer(t, h, "[extensions]\ncurl = true\nintl = true\n")

	got = runCommand(t, i18n.English, installService(h, server), "update", "8.5", "--json")
	intl := []any{map[string]any{"code": "missing_dll", "extension": "intl"}}
	versions := []any{map[string]any{
		"minor": "8.5", "from": "8.5.12", "to": "8.5.13", "status": "updated", "reason": "", "error": nil, "notices": intl, "aside_later": "",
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

	builds := latestBuilds(t)
	m := outdatedOnOldRuntime(t, builds...)
	service := serviceOf(m.home, m.opts)

	got := runInTerminal(t, i18n.English, typed("n\n"), service, "update")
	want := commandRun{
		stdout: "PHP 8.4 keeps 8.4.15, because its new patch needs the Visual C++ Redistributable 14.50 or newer. " +
			"Install it from " + m.url + ", then run phpv update 8.4 again.\n" +
			"PHP 8.5 keeps 8.5.12, because its new patch needs the Visual C++ Redistributable 14.50 or newer. " +
			"Install it from " + m.url + ", then run phpv update 8.5 again.\n",
		stderr: "Downloading " + m.server.URL + builds[0].Path() + ".\n" +
			"PHP 8.4 needs the Visual C++ Redistributable 14.50 or newer, and Windows has 14.44.\n" +
			consoletest.Question("Install the latest Visual C++ Redistributable from Microsoft now? Windows asks for administrator rights.", "[yes/no]") +
			"Downloading " + m.server.URL + builds[1].Path() + ".\n",
		code: 1,
	}

	if got != want {
		t.Errorf("phpv update answered no = %+v, want %+v", got, want)
	}

	json := runInTerminal(t, i18n.English, typed("n\n"), service, "update", "--json")
	versions := []any{
		map[string]any{"minor": "8.4", "from": "8.4.15", "to": "8.4.16", "status": "kept", "reason": "vc_runtime_missing", "error": nil, "notices": []any{}, "aside_later": "",
			"source": m.server.URL + builds[0].Path()},
		map[string]any{"minor": "8.5", "from": "8.5.12", "to": "8.5.13", "status": "kept", "reason": "vc_runtime_missing", "error": nil, "notices": []any{}, "aside_later": "",
			"source": m.server.URL + builds[1].Path()},
	}
	vc := map[string]any{"needed": "14.50", "installed": "14.44", "enough": false, "outcome": "refused"}

	document, _ := decodeJSON(t, json).(map[string]any)
	if diff := cmp.Diff([]any{versions, vc}, []any{document["versions"], document["vc_runtime"]}); diff != "" || json.code != 1 {
		t.Errorf("phpv update --json answered no = exit %d, (-want +got):\n%s", json.code, diff)
	}

	if len(m.windows.runs) != 0 {
		t.Errorf("phpv update answered no ran the installer %d times, want none", len(m.windows.runs))
	}

	assertPatch(t, m.home, "8.4", "8.4.15")
	assertPatch(t, m.home, "8.5", "8.5.12")
	assertNothingLeft(t, m.home)
}

func TestCommands_UpdateKeepsThePatchesInSpanishWithoutAnAnswer(t *testing.T) {
	t.Parallel()

	m := outdatedOnOldRuntime(t, latestBuilds(t)...)

	got := runCommand(t, "es", serviceOf(m.home, m.opts), "update", "8.5")
	assertTranslated(t, []string{"update", "8.5"}, got.stdout, got.stderr)

	if got.code != 1 || got.stdout == "" {
		t.Errorf("phpv update 8.5 in Spanish with no answer = %+v, want its line and exit code 1", got)
	}
}

func TestCommands_UpdateAsksOnceAndInstallsTheRuntimeBeforeTheStagedPHPStarts(t *testing.T) {
	t.Parallel()

	builds := []phpbuildtest.Build{refusingBuild(t, "8.4.16"), fakeBuild(t, "8.5.13", "", commonDLLs())}
	m := outdatedOnOldRuntime(t, builds...)
	m.windows.startAfterInstaller(t, m.home, "8.4")

	got := runCommand(t, i18n.English, serviceOf(m.home, m.opts), "update", "--yes")
	want := commandRun{
		stdout: "Updated PHP 8.4 from 8.4.15 to 8.4.16.\nUpdated PHP 8.5 from 8.5.12 to 8.5.13.\n",
		stderr: "Downloading " + m.server.URL + builds[0].Path() + ".\n" +
			"PHP 8.4 needs the Visual C++ Redistributable 14.50 or newer, and Windows has 14.44.\n" +
			"Downloading " + m.url + ".\nInstalled the Visual C++ Redistributable.\n" +
			"Downloading " + m.server.URL + builds[1].Path() + ".\n",
	}

	if got != want || len(m.windows.runs) != 1 {
		t.Errorf("phpv update --yes = %+v, %d installer runs, want %+v and one", got, len(m.windows.runs), want)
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
	want := commandRun{stdout: "PHP 8.4 está al día: 8.4.16.\nPHP 8.5 está al día: 8.5.13.\n"}

	if got != want || sent.Load() != 0 {
		t.Errorf("phpv update in Spanish of versions up to date with an old runtime = %+v, %d installers sent, want %+v and none", got, sent.Load(), want)
	}
}

func TestCommands_UpdateOffersNothingWhenTheRuntimeServesTheNewBuilds(t *testing.T) {
	t.Parallel()

	builds := latestBuilds(t)
	m := outdatedOnOldRuntime(t, builds...)
	m.windows.installed = platform.LinkerVersion{Major: 14, Minor: 50}

	got := runCommand(t, i18n.English, serviceOf(m.home, m.opts), "update")
	want := commandRun{
		stdout: "Updated PHP 8.4 from 8.4.15 to 8.4.16.\nUpdated PHP 8.5 from 8.5.12 to 8.5.13.\n",
		stderr: "Downloading " + m.server.URL + builds[0].Path() + ".\nDownloading " + m.server.URL + builds[1].Path() + ".\n",
	}

	if got != want || len(m.windows.runs) != 0 {
		t.Errorf("phpv update with a runtime that serves the builds = %+v, %d installer runs, want %+v and none", got, len(m.windows.runs), want)
	}
}

func TestCommands_UninstallSaysWhichVersionItRemoved(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		lang i18n.Lang
		args []string
		want string
	}{
		{lang: i18n.English, args: []string{"uninstall", "8.4"}, want: "Removed PHP 8.4.\n"},
		{lang: "es", args: []string{"uninstall", "8.4"}, want: "PHP 8.4 eliminada.\n"},
		{lang: i18n.English, args: []string{"uninstall", "8.4", "--json"}, want: "{\n  \"minor\": \"8.4\",\n  \"removed\": true\n}\n"},
	} {
		h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
		activate(t, h, "8.5")

		assertRun(t, runCommand(t, tc.lang, serviceOf(h, Options{ProductVersion: readPatch}), tc.args...), tc.want)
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
			code: "download_failed", exit: 1},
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
