package versions

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// installService returns what builds a Service of h that downloads from
// server, with retries that wait a millisecond, on a machine whose VC++
// runtime serves every PHP.
func installService(h home.Home, server *phpbuildtest.Server) func() (*Service, error) {
	return serviceOf(h, Options{
		ProductVersion: readPatch,
		CheckVCRuntime: enoughRuntime,
		Client:         download.New(download.Options{Backoff: time.Millisecond}),
		DownloadsURL:   server.URL,
	})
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
	server := phpbuildtest.NewServer(t, fakeBuild(t, "8.5.13", "", commonDLLs()))
	service := installService(h, server)
	dir := filepath.Join(h.VersionsDir(), "8.5")
	enough := map[string]any{"needed": "14.40", "installed": "14.44", "enough": true, "outcome": ""}
	refused := map[string]any{"outcome": "refused", "version": ""}

	results := []map[string]any{
		{"minor": "8.5", "patch": "8.5.13", "path": dir, "already_installed": false, "active": true,
			"notices": []any{map[string]any{"code": "missing_dll", "extension": "intl"}}, "vc_runtime": enough, "composer": refused},
		{"minor": "8.5", "patch": "8.5.13", "path": dir, "already_installed": true, "active": true, "notices": []any{}, "vc_runtime": enough, "composer": refused},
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

	install := []string{"install", "8.5"}

	return []failure{
		{name: "install_no_build", args: []string{"install", "8.6"}, service: failingBuild("", "", 0), code: "build_not_found", exit: 1},
		{name: "install_server_error", args: install, service: failingBuild("", "", phpbuildtest.ServerError), code: "download_failed", exit: 1},
		{name: "install_cut_download", args: install, service: failingBuild("", "", phpbuildtest.CutBody), code: "download_failed", exit: 1},
		{name: "install_wrong_checksum", args: install, service: failingBuild("", "", phpbuildtest.WrongChecksum), code: "checksum_mismatch", exit: 1},
		{name: "install_php_does_not_start", args: install, service: failingBuild("phpv_test.startup_error = broken on purpose\n", "", 0),
			code: "php_startup_failed", exit: 1},
		{name: "install_missing_dll", args: install, service: failingBuild("", "[extensions]\nxdebug = true\n", 0), code: "missing_dll", exit: 1},
		{name: "install_locked", args: install, service: lockedFolder, code: "locked", exit: 1},
		{name: "install_patch", args: []string{"install", "8.5.13"}, service: failingBuild("", "", 0), code: "version_invalid", exit: 2},
	}
}
