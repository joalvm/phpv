package versions

import (
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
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

	h, _, server := outdatedFolder(t, latestBuilds(t)...)

	got := runCommand(t, i18n.English, installService(h, server), "update", "--json")
	want := map[string]any{
		"versions": []any{
			map[string]any{"minor": "8.4", "from": "8.4.15", "to": "8.4.16", "status": "updated", "notices": []any{}, "aside_later": ""},
			map[string]any{"minor": "8.5", "from": "8.5.12", "to": "8.5.13", "status": "updated", "notices": []any{}, "aside_later": ""},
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
	versions := []any{map[string]any{"minor": "8.5", "from": "8.5.12", "to": "8.5.13", "status": "updated", "notices": intl, "aside_later": ""}}

	document, _ := decodeJSON(t, got).(map[string]any)
	if diff := cmp.Diff(versions, document["versions"]); diff != "" || got.code != 0 || got.stderr != "" {
		t.Errorf("phpv update 8.5 --json with intl on = exit %d, stderr %q, versions (-want +got):\n%s", got.code, got.stderr, diff)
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
		{name: "update_server_error", args: []string{"update"}, service: outdated(phpbuildtest.ServerError, "", false), code: "download_failed", exit: 1},
		{name: "update_wrong_checksum", args: []string{"update"}, service: outdated(phpbuildtest.WrongChecksum, "", false),
			code: "checksum_mismatch", exit: 1},
		{name: "update_php_does_not_start", args: []string{"update"}, service: outdated(0, "phpv_test.startup_error = broken on purpose\n", false),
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
