package versions

import (
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/platform"
)

// installService returns what builds a Service of h that downloads from
// server, with retries that wait a millisecond, on a machine whose VC++
// runtime serves every PHP.
func installService(h home.Home, server *phpbuildtest.Server) func() (*Service, error) {
	return serviceOf(h, installOptions(server))
}

func TestCommands_InstallPrintsTheResultOnStdoutAndWhatItDoesOnStderr(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	build := fakeBuild(t, "8.5.13", "", commonDLLs())
	server := phpbuildtest.NewServer(t, build)
	service := installService(h, server)
	dir := filepath.Join(h.VersionsDir(), "8.5")

	first := runCommand(t, i18n.English, service, "install", "8.5")
	want := commandRun{
		stdout: "Installed PHP 8.5.13 in " + dir + ".\nPHP 8.5 is the active version now.\n",
		stderr: "Downloading " + server.URL + build.Path() + ".\n" +
			"PHP 8.5 skips intl, which the global layer turns on: its build has no php_intl.dll.\n",
	}
	if first != want {
		t.Errorf("phpv install 8.5 = %+v, want %+v", first, want)
	}

	again := runCommand(t, "es", service, "install", "8.5")
	want = commandRun{stdout: "PHP 8.5.13 ya está instalada. Ejecuta phpv update 8.5 para obtener su último parche.\n"}
	if again != want {
		t.Errorf("phpv install 8.5 of an installed version in Spanish = %+v, want %+v", again, want)
	}
}

func TestCommands_InstallWarnsOfARealCurrentFolderAndLeavesTheVersionInactive(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	if err := os.MkdirAll(h.CurrentPath(), 0o750); err != nil {
		t.Fatal(err)
	}

	build := fakeBuild(t, "8.5.13", "", commonDLLs())
	server := phpbuildtest.NewServer(t, build)
	dir := filepath.Join(h.VersionsDir(), "8.5")

	got := runCommand(t, i18n.English, installService(h, server), "install", "8.5")
	want := commandRun{
		stdout: "Installed PHP 8.5.13 in " + dir + ".\n",
		stderr: "Downloading " + server.URL + build.Path() + ".\n" +
			"PHP 8.5 skips intl, which the global layer turns on: its build has no php_intl.dll.\n" +
			h.CurrentPath() + " is a real folder, not the link that phpv switches, so PHP 8.5 stays inactive. " +
			"Move that folder out of the phpv folder, then run phpv use 8.5.\n",
	}

	if got != want {
		t.Errorf("phpv install 8.5 with a real current folder = %+v, want %+v", got, want)
	}

	if info, err := os.Lstat(h.CurrentPath()); err != nil || info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
		t.Errorf("current after phpv install 8.5 = %v, %v, want the real folder as it was", info, err)
	}
}

func TestCommands_InstallAsJSONHoldsTheNoticesAndPrintsNothingElse(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	build := fakeBuild(t, "8.5.13", "", commonDLLs())
	server := phpbuildtest.NewServer(t, build)
	service := installService(h, server)
	dir := filepath.Join(h.VersionsDir(), "8.5")
	enough := map[string]any{"needed": "14.40", "installed": "14.44", "enough": true, "outcome": ""}
	refused := map[string]any{"outcome": "refused", "version": ""}

	results := []map[string]any{
		{"minor": "8.5", "patch": "8.5.13", "path": dir, "already_installed": false, "active": true, "source": server.URL + build.Path(),
			"notices": []any{map[string]any{"code": "missing_dll", "extension": "intl"}}, "vc_runtime": enough, "composer": refused},
		{"minor": "8.5", "patch": "8.5.13", "path": dir, "already_installed": true, "active": true, "source": "", "notices": []any{}, "vc_runtime": enough, "composer": refused},
	}

	for _, want := range results {
		got := runCommand(t, i18n.English, service, "install", "8.5", "--json")
		if diff := cmp.Diff(want, decodeJSON(t, got)); diff != "" || got.stderr != "" || got.code != 0 {
			t.Errorf("phpv install 8.5 --json = exit %d, stderr %q, (-want +got):\n%s", got.code, got.stderr, diff)
		}
	}
}

func TestCommands_InstallOfASecondVersionSaysNothingOfTheActiveOne(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16"})
	activate(t, h, "8.4")

	module := commonDLLs()
	module["intl"] = module["curl"]
	server := phpbuildtest.NewServer(t, fakeBuild(t, "8.5.13", "", module))

	got := runCommand(t, i18n.English, installService(h, server), "install", "8.5")
	if want := "Installed PHP 8.5.13 in " + filepath.Join(h.VersionsDir(), "8.5") + ".\n"; got.stdout != want || got.code != 0 {
		t.Errorf("phpv install 8.5 beside an active 8.4 = %+v, want stdout %q", got, want)
	}
}

// refusalFile is the file that makes the fake PHP beside it not start, as
// package fakephp reads it, and runtimeRefusal is what it holds: the exit
// code, then what PHP prints on stderr when the VC++ runtime of Windows is
// older than its build needs.
const (
	refusalFile    = "fakephp-refuses.txt"
	runtimeRefusal = "1\nPHP Warning:  'vcruntime140.dll' 14.38 is not compatible with this PHP build linked with 14.40 in Unknown on line 0\n"
)

// refusingBuild returns fakeBuild whose php.exe does not start, as a PHP
// does until the VC++ runtime that it needs is installed.
func refusingBuild(t *testing.T, patch string) phpbuildtest.Build {
	t.Helper()

	build := fakeBuild(t, patch, "", commonDLLs())
	build.Files[refusalFile] = []byte(runtimeRefusal)

	return build
}

// startAfterInstaller makes the staged php.exe of minor start once the
// installer of the runtime runs, as it does when it needed that runtime.
func (w *fakeWindows) startAfterInstaller(t *testing.T, h home.Home, minor string) {
	t.Helper()

	w.onRun = func() {
		if err := os.Remove(filepath.Join(h.VersionsDir(), ".tmp-"+minor, refusalFile)); err != nil {
			t.Errorf("start the staged PHP of %s: %v", minor, err)
		}
	}
}

// scratch is an empty phpv folder on a machine that gets builds from a
// fake downloads.php.net and the installer of the VC++ runtime from a fake
// Microsoft.
type scratch struct {
	home home.Home

	// opts are the options of its Service, server is the downloads.php.net,
	// url the URL of the installer, and sent counts the installers that the
	// fake Microsoft sent.
	opts   Options
	server *phpbuildtest.Server
	url    string
	sent   *atomic.Int32
}

// installFromScratch returns an empty phpv folder, with a phar so phpv
// offers no Composer, on the Windows w, where downloads.php.net publishes
// build.
func installFromScratch(t *testing.T, w *fakeWindows, build phpbuildtest.Build) scratch {
	t.Helper()

	h := newFolder(t, nil)
	writePhar(t, h, "a phar, so phpv offers no Composer")

	server := phpbuildtest.NewServer(t, build)
	url, sent := installerServer(t)

	opts := w.options(url)
	opts.Sources = phpbuild.Sources{Downloads: server.URL}

	return scratch{home: h, opts: opts, server: server, url: url, sent: sent}
}

func TestCommands_InstallOffersTheRuntimeBeforeTheStagedPHPStarts(t *testing.T) {
	t.Parallel()

	const old = "PHP 8.5 needs the Visual C++ Redistributable 14.40 or newer, and Windows has 14.38.\n"

	question := consoletest.Question("Install the latest Visual C++ Redistributable from Microsoft now? Windows asks for administrator rights.", "[yes/no]")

	tests := []struct {
		name  string
		typed *string
		args  []string
		ask   string
	}{
		{name: "yes_installs", args: []string{"install", "8.5", "--yes"}},
		{name: "enter_installs", typed: typed("\n"), args: []string{"install", "8.5"}, ask: question},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			w := &fakeWindows{installed: platform.LinkerVersion{Major: 14, Minor: 38}}
			build := refusingBuild(t, "8.5.13")
			m := installFromScratch(t, w, build)
			w.startAfterInstaller(t, m.home, "8.5")

			got := runInTerminal(t, i18n.English, tc.typed, serviceOf(m.home, m.opts), tc.args...)
			want := commandRun{
				stdout: "Installed PHP 8.5.13 in " + filepath.Join(m.home.VersionsDir(), "8.5") + ".\nPHP 8.5 is the active version now.\n",
				stderr: "Downloading " + m.server.URL + build.Path() + ".\n" + old + tc.ask +
					"Downloading " + m.url + ".\nInstalled the Visual C++ Redistributable.\n" +
					"PHP 8.5 skips intl, which the global layer turns on: its build has no php_intl.dll.\n",
			}

			if got != want {
				t.Errorf("phpv %q = %+v, want %+v", tc.args, got, want)
			}

			if len(w.runs) != 1 {
				t.Errorf("phpv %q ran the installer %d times, want once", tc.args, len(w.runs))
			}

			assertNothingLeft(t, m.home)
		})
	}
}

func TestCommands_InstallHoldsTheRuntimeOfAFirstInstallInItsJSONResult(t *testing.T) {
	t.Parallel()

	w := &fakeWindows{installed: platform.LinkerVersion{Major: 14, Minor: 38}}
	m := installFromScratch(t, w, refusingBuild(t, "8.5.13"))
	w.startAfterInstaller(t, m.home, "8.5")

	got := runCommand(t, i18n.English, serviceOf(m.home, m.opts), "install", "8.5", "--json", "--yes")

	document, ok := decodeJSON(t, got).(map[string]any)
	if !ok || got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv install 8.5 --json --yes = %+v, want one JSON object and nothing on stderr", got)
	}

	want := map[string]any{"needed": "14.40", "installed": "14.50", "enough": true, "outcome": "installed"}
	if diff := cmp.Diff(want, document["vc_runtime"]); diff != "" {
		t.Errorf("phpv install 8.5 --json --yes vc_runtime (-want +got):\n%s", diff)
	}
}

func TestCommands_InstallStopsWhenTheRuntimeStillDoesNotServeTheBuild(t *testing.T) {
	t.Parallel()

	const hint = ", then run the command again"

	question := consoletest.Question("Install the latest Visual C++ Redistributable from Microsoft now? Windows asks for administrator rights.", "[yes/no]")

	old := platform.LinkerVersion{Major: 14, Minor: 38}
	missing := "PHP 8.5 needs the Visual C++ Redistributable 14.40 or newer, and Windows has none"
	stale := "PHP 8.5 needs the Visual C++ Redistributable 14.40 or newer, and Windows has 14.38"

	tests := []struct {
		name    string
		windows fakeWindows
		typed   *string
		args    []string
		stderr  func(download, runtime string) string

		// runs counts the runs of the installer, and downloads the times
		// that the installer was downloaded.
		runs, downloads int
	}{
		{name: "no_terminal_asks_nothing", args: []string{"install", "8.5"}, stderr: func(download, runtime string) string {
			return download + missing + ".\n" + consoletest.ErrorBlock(missing, "Install it from "+runtime+hint)
		}},
		{name: "answer_no", windows: fakeWindows{installed: old}, typed: typed("n\n"), args: []string{"install", "8.5"},
			stderr: func(download, runtime string) string {
				return download + stale + ".\n" + question + consoletest.ErrorBlock(stale, "Install it from "+runtime+hint)
			}},
		{name: "installer_fails", windows: fakeWindows{installed: old, exitCode: 1}, args: []string{"install", "8.5", "--yes"}, runs: 1, downloads: 1,
			stderr: func(download, runtime string) string {
				return download + stale + ".\nDownloading " + runtime + ".\nphpv could not install the Visual C++ Redistributable.\n" +
					consoletest.ErrorBlock(stale, "Install it from "+runtime+hint)
			}},
		{name: "bad_signature", windows: fakeWindows{installed: old, unsigned: true}, args: []string{"install", "8.5", "--yes"}, downloads: 1,
			stderr: func(download, runtime string) string {
				return download + stale + ".\nDownloading " + runtime + ".\n" +
					"The installer of the Visual C++ Redistributable is not signed by Microsoft Corporation, so phpv deleted it without running it.\n" +
					consoletest.ErrorBlock(stale, "Install it from "+runtime+hint)
			}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			w := &tc.windows
			build := refusingBuild(t, "8.5.13")
			m := installFromScratch(t, w, build)

			got := runInTerminal(t, i18n.English, tc.typed, serviceOf(m.home, m.opts), tc.args...)
			want := commandRun{stderr: tc.stderr("Downloading "+m.server.URL+build.Path()+".\n", m.url), code: 1}

			if got != want {
				t.Errorf("phpv %q = %+v, want %+v", tc.args, got, want)
			}

			// An installer is downloaded only to be run.
			if len(w.runs) != tc.runs || int(m.sent.Load()) != tc.downloads {
				t.Errorf("phpv %q ran the installer %d times after %d downloads, want %d and %d",
					tc.args, len(w.runs), m.sent.Load(), tc.runs, tc.downloads)
			}

			assertNotInstalled(t, m.home, "8.5")
		})
	}
}

// installFailures returns the ways phpv install fails, each with its
// code and exit code.
func installFailures() []failure {
	failingBuild := func(extra, layer string, fail phpbuildtest.Failure) func(t *testing.T) func() (*Service, error) {
		return func(t *testing.T) func() (*Service, error) {
			t.Helper()

			h := newFolder(t, nil)
			if layer != "" {
				writeLayer(t, h, "8.5", layer)
			}

			build := fakeBuild(t, "8.5.13", extra, commonDLLs())
			server := phpbuildtest.NewServer(t, build)

			if fail != 0 {
				server.Fail(build.Path(), fail)
			}

			return installService(h, server)
		}
	}

	tooLarge := func(t *testing.T) func() (*Service, error) {
		t.Helper()

		server := phpbuildtest.NewServer(t, fakeBuild(t, "8.5.13", "", commonDLLs()))
		opts := installOptions(server)
		opts.MaxBuildSize = 1 << 10

		return serviceOf(newFolder(t, nil), opts)
	}

	runtimeMissing := func(t *testing.T) func() (*Service, error) {
		t.Helper()

		m := installFromScratch(t, &fakeWindows{}, refusingBuild(t, "8.5.13"))

		return serviceOf(m.home, m.opts)
	}

	install := []string{"install", "8.5"}

	return []failure{
		{name: "install_no_build", args: []string{"install", "8.6"}, service: failingBuild("", "", 0), code: "build_not_found", exit: 1},
		{name: "install_server_error", args: install, service: failingBuild("", "", phpbuildtest.ServerError), code: "download_failed", exit: 1},
		{name: "install_cut_download", args: install, service: failingBuild("", "", phpbuildtest.CutBody), code: "download_failed", exit: 1},
		{name: "install_wrong_checksum", args: install, service: failingBuild("", "", phpbuildtest.WrongChecksum), code: "download_failed", exit: 1},
		{name: "install_build_too_large", args: install, service: tooLarge, code: "build_too_large", exit: 1},
		{name: "install_php_does_not_start", args: install, service: failingBuild("phpv_test.startup_error = broken on purpose\n", "", 0),
			code: "php_startup_failed", exit: 1},
		{name: "install_missing_dll", args: install, service: failingBuild("", "[extensions]\nxdebug = true\n", 0), code: "missing_dll", exit: 1},
		{name: "install_runtime_missing", args: install, service: runtimeMissing, code: "vc_runtime_missing", exit: 1},
		{name: "install_locked", args: install, service: lockedFolder, code: "locked", exit: 1},
		{name: "install_volume_without_junctions", args: install, service: withoutJunctions, code: "junction_unsupported", exit: 1},
		{name: "install_patch", args: []string{"install", "8.5.13"}, service: failingBuild("", "", 0), code: "version_invalid", exit: 2},
	}
}

func TestCommands_AVolumeWithoutJunctionsNamesTheFolderAndTheFixInEnglishAndSpanish(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})
	service := serviceOf(h, Options{ProductVersion: readPatch, CheckJunctionVolume: refusingVolume})

	tests := []struct {
		name string
		lang i18n.Lang
		args []string
		want string
	}{
		{
			name: "install_in_english", lang: i18n.English, args: []string{"install", "8.5"},
			want: consoletest.ErrorBlock(consoletest.Piece(h.Root())+" is on a drive that cannot hold the link that phpv switches", "Set PHPV_HOME to a folder on a local NTFS drive, then run phpv setup again"),
		},
		{
			name: "use_in_spanish", lang: "es", args: []string{"use", "8.5"},
			want: consoletest.ErrorBlock(consoletest.Piece(h.Root())+" está en una unidad que no admite el enlace que phpv cambia", "Define PHPV_HOME como una carpeta de una unidad NTFS local y vuelve a ejecutar phpv setup"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got, want := runCommand(t, tc.lang, service, tc.args...), (commandRun{code: 1, stderr: tc.want}); got != want {
				t.Errorf("phpv %v on a volume without junctions = %+v, want %+v", tc.args, got, want)
			}
		})
	}
}
