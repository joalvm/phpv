//go:build e2e && windows

// The real end-to-end tests run phpv against downloads.php.net, the real
// PHP builds and the real system functions of this machine. They
// download three builds of 26 to 36 MB each, so they run in e2e-real.yml
// and on purpose, never in ci.yml:
//
//	go test -tags e2e -count=1 -run '^TestRealPHP_' ./internal/app
//
// With PHPV_E2E_ZIPS naming a folder, the zips stay there between runs.

package app_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/app"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/platform"
)

// realSettings is the [settings] table of the global layer of the real
// end-to-end tests: one setting for each side of the spec's Rendering
// php.ini, Values, each on a string directive that PHP does not check
// when it starts.
const realSettings = `user_agent = "E_ALL & ~(E_NOTICE | E_DEPRECATED)"
"mail.log" = 'C:\Program Files (x86)\php\mail.log'
"session.save_path" = '\\server\share\sessions'
sendmail_from = '$HOME, ${HOME} and C:\$x'
doc_root = 'C:\php\www\'
`

// realExtensions are the extensions of the global layer of the real
// end-to-end tests: those of the first global layer.
func realExtensions() []string {
	return []string{"curl", "fileinfo", "intl", "mbstring", "openssl", "sodium", "zip"}
}

// realBuild is what the real end-to-end tests know of the build of a PHP
// version, as checked on 2026-12-10.
type realBuild struct {
	// allErrors is E_ALL: 32767 in PHP 7.4, and 30719 from 8.4 on, which
	// took E_STRICT out of it.
	allErrors int
	// noGD is true for a build with no php_gd.dll in ext, which phpv
	// skips for a layer that turns gd on.
	noGD bool
}

// realBuilds returns what the real end-to-end tests know of the build of
// each version they install.
func realBuilds() map[string]realBuild {
	return map[string]realBuild{
		"7.4": {allErrors: 32767, noGD: true},
		"8.4": {allErrors: 30719},
		"8.5": {allErrors: 30719},
	}
}

// readBack is each setting of realSettings as PHP minor must read it: the
// expression as its number, and every other value as written.
func readBack(minor string) map[string]string {
	const eNotice, eDeprecated = 8, 8192

	return map[string]string{
		"user_agent":        strconv.Itoa(realBuilds()[minor].allErrors &^ (eNotice | eDeprecated)),
		"mail.log":          `C:\Program Files (x86)\php\mail.log`,
		"session.save_path": `\\server\share\sessions`,
		"sendmail_from":     `$HOME, ${HOME} and C:\$x`,
		"doc_root":          `C:\php\www\`,
	}
}

func TestRealPHP_InstallsSwitchesUpdatesAndUninstallsVersions(t *testing.T) {
	t.Parallel()

	// A letter beyond ASCII in the phpv folder, as in C:\Users\José.
	root := filepath.Join(t.TempDir(), "phpv José")
	writeRealLayer(t, root)

	phpv := realPHPV(t, root, startZipCache(t))
	patches := installRealVersions(t, phpv, root)

	assertDocument(t, phpv, []string{"use", "8.5"}, map[string]any{"minor": "8.5", "patch": patches["8.5"], "path_warning": "", "other_php": ""})

	if got := phpv("current"); got.code != 0 || got.stdout != patches["8.5"]+"\n" || got.stderr != "" {
		t.Errorf("phpv current = exit %d, stdout %q, stderr %q, want %q and exit 0", got.code, got.stdout, got.stderr, patches["8.5"]+"\n")
	}

	assertDocument(t, phpv, []string{"list"}, map[string]any{"versions": []any{
		map[string]any{"minor": "7.4", "patch": patches["7.4"], "active": false, "damaged": false},
		map[string]any{"minor": "8.4", "patch": patches["8.4"], "active": false, "damaged": false},
		map[string]any{"minor": "8.5", "patch": patches["8.5"], "active": true, "damaged": false},
	}})

	// The active version, through current, and the other ones.
	assertPHPReadsTheLayer(t, filepath.Join(root, "current"), "8.5")
	assertPHPReadsTheLayer(t, filepath.Join(root, "versions", "8.4"), "8.4")
	assertPHPReadsTheLayer(t, filepath.Join(root, "versions", "7.4"), "7.4")

	assertRemote(t, phpv, patches)
	assertUpToDate(t, phpv, patches)

	assertDocument(t, phpv, []string{"uninstall", "8.4"}, map[string]any{"minor": "8.4", "removed": true})

	if _, err := os.Stat(filepath.Join(root, "versions", "8.4")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat of the folder of 8.4 after phpv uninstall 8.4 = %v, want it gone", err)
	}

	assertDocument(t, phpv, []string{"list"}, map[string]any{"versions": []any{
		map[string]any{"minor": "7.4", "patch": patches["7.4"], "active": false, "damaged": false},
		map[string]any{"minor": "8.5", "patch": patches["8.5"], "active": true, "damaged": false},
	}})
}

// TestRealPHP_ExtensionsTurnOnAndOffInTheLayersThatCarryThem does not call
// t.Parallel: it shares the folder of cached zips with the other real
// tests, and two of them cannot fill or tidy it at once.
func TestRealPHP_ExtensionsTurnOnAndOffInTheLayersThatCarryThem(t *testing.T) {
	root := filepath.Join(t.TempDir(), "phpv José")
	writeRealLayer(t, root)

	phpv := realPHPV(t, root, startZipCache(t))
	installRealVersions(t, phpv, root)

	assertGD(t, root, map[string]bool{"7.4": false, "8.4": false, "8.5": false})

	// The global layer reaches every version, and phpv skips gd in the
	// one that has no php_gd.dll.
	assertDocument(t, phpv, []string{"ext", "enable", "gd"}, writingOf("global", "on", "7.4", "8.4", "8.5"))
	assertGD(t, root, map[string]bool{"7.4": false, "8.4": true, "8.5": true})

	// The layer of 8.4 turns gd off there, and in no other version.
	assertDocument(t, phpv, []string{"ext", "disable", "gd", "--php", "8.4"}, writingOf("8.4", "off", "8.4"))
	assertGD(t, root, map[string]bool{"7.4": false, "8.4": false, "8.5": true})
}

// TestRealPHP_SettingsKeepTheCommentsAndOrderOfTheLayerFile does not call
// t.Parallel, for the reason of the test above.
func TestRealPHP_SettingsKeepTheCommentsAndOrderOfTheLayerFile(t *testing.T) {
	root := filepath.Join(t.TempDir(), "phpv José")
	layerFile := filepath.Join(root, "config", "global.toml")
	layer := commentedLayer()

	if err := os.MkdirAll(filepath.Dir(layerFile), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(layerFile, []byte(layer), 0o600); err != nil {
		t.Fatal(err)
	}

	phpv := realPHPV(t, root, startZipCache(t))
	installRealVersions(t, phpv, root)

	// A directive of the layer changes where it is, and a new one goes at
	// the end of its table, with every comment and every other line as it
	// was.
	for _, args := range [][]string{{"ini", "set", "memory_limit", "512M"}, {"ini", "set", "post_max_size", "20M"}} {
		if got := phpv(args...); got.code != 0 {
			t.Fatalf("phpv %s = exit %d, stderr %q, want exit 0", strings.Join(args, " "), got.code, got.stderr)
		}
	}

	want := strings.Replace(layer, `memory_limit = "128M"`, `memory_limit = "512M"`, 1) + "post_max_size = \"20M\"\n"
	if got, err := os.ReadFile(layerFile); err != nil || string(got) != want {
		t.Errorf("the global layer after phpv ini set = %q, %v, want %q", got, err, want)
	}

	assertDocument(t, phpv, []string{"ini", "set", "memory_limit", "1G", "--php", "8.4"}, map[string]any{
		"layer":     "8.4",
		"changed":   []any{map[string]any{"kind": "setting", "name": "memory_limit", "value": "1G"}},
		"unchanged": []any{},
		"versions":  []any{map[string]any{"version": "8.4", "written": true, "skipped": []any{}, "backup": nil, "error": nil}},
		"notices":   []any{},
	})

	assertMemoryLimits(t, root, map[string]string{"8.4": "1G", "8.5": "512M", "7.4": "512M"})
}

// assertMemoryLimits fails the test unless PHP of each minor in root, with
// its php.ini, reads memory_limit as want says and post_max_size as 20M.
func assertMemoryLimits(t *testing.T, root string, want map[string]string) {
	t.Helper()

	for minor, memory := range want {
		folder := filepath.Join(root, "versions", minor)

		settings, err := phpexec.New(filepath.Join(folder, "php.exe")).Settings(t.Context(), filepath.Join(folder, "php.ini"))
		if err != nil {
			t.Fatalf("read the settings of PHP in %s: %v", folder, err)
		}

		if settings["memory_limit"] != memory || settings["post_max_size"] != "20M" {
			t.Errorf("PHP %s reads memory_limit = %q and post_max_size = %q, want %q and %q",
				minor, settings["memory_limit"], settings["post_max_size"], memory, "20M")
		}
	}
}

// TestRealPHP_ASettingThatBreaksPHPsStartupChangesNothing does not call
// t.Parallel, for the reason of the test above.
func TestRealPHP_ASettingThatBreaksPHPsStartupChangesNothing(t *testing.T) {
	root := filepath.Join(t.TempDir(), "phpv José")
	writeRealLayer(t, root)

	phpv := realPHPV(t, root, startZipCache(t))
	installRealVersions(t, phpv, root)

	before := map[string]string{"global.toml": readText(t, filepath.Join(root, "config", "global.toml"))}
	for _, minor := range []string{"7.4", "8.4", "8.5"} {
		before[minor] = readText(t, filepath.Join(root, "versions", minor, "php.ini"))
	}

	// date.timezone with a zone that does not exist makes PHP print a
	// warning of its startup, and start all the same.
	got := phpv("ini", "set", "date.timezone", "Foo/Bar")
	if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "PHP Startup") ||
		!strings.Contains(got.stderr, "Invalid date.timezone value 'Foo/Bar'") {
		t.Errorf("phpv ini set date.timezone Foo/Bar = %+v, want exit 1 and the PHP Startup line of PHP", got)
	}

	after := map[string]string{"global.toml": readText(t, filepath.Join(root, "config", "global.toml"))}
	for _, minor := range []string{"7.4", "8.4", "8.5"} {
		after[minor] = readText(t, filepath.Join(root, "versions", minor, "php.ini"))
	}

	if diff := cmp.Diff(before, after); diff != "" {
		t.Errorf("the global layer and the php.ini of each version after a phpv ini set that PHP refused (-want +got):\n%s", diff)
	}

	if _, err := os.Stat(filepath.Join(root, "config", "8.5.toml")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat of a layer of 8.5 after a phpv ini set that PHP refused = %v, want none", err)
	}
}

// TestRealPHP_AHandEditBlocksRegenerationUntilImportOrForce does not call
// t.Parallel, for the reason of the test above.
func TestRealPHP_AHandEditBlocksRegenerationUntilImportOrForce(t *testing.T) {
	root := filepath.Join(t.TempDir(), "phpv José")
	writeRealLayer(t, root)

	phpv := realPHPV(t, root, startZipCache(t))
	installRealVersions(t, phpv, root)

	ini := func(minor string) string { return filepath.Join(root, "versions", minor, "php.ini") }
	edited := readText(t, ini("8.5")) + "extension=gd\nmemory_limit = 333M\n"

	if err := os.WriteFile(ini("8.5"), []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}

	// The hand edit stops a change, and leaves the php.ini as it is.
	got := phpv("ini", "set", "post_max_size", "20M")
	if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "Someone edited the php.ini of PHP 8.5 by hand") ||
		!strings.Contains(got.stderr, "phpv ini import") || readText(t, ini("8.5")) != edited {
		t.Errorf("phpv ini set post_max_size 20M after a hand edit = %+v, want exit 1 and the php.ini as it was edited", got)
	}

	assertImportKeepsTheEdits(t, phpv, root, edited)

	if got := phpv("ini", "set", "post_max_size", "20M"); got.code != 0 {
		t.Errorf("phpv ini set post_max_size 20M after phpv ini import = %+v, want exit 0", got)
	}

	assertForceOverwritesAHandEdit(t, phpv, root)
}

// assertForceOverwritesAHandEdit edits the php.ini of 8.4 by hand, runs a
// change with --force, and fails the test unless the php.ini of 8.4 no
// longer holds the edit.
func assertForceOverwritesAHandEdit(t *testing.T, phpv func(args ...string) run, root string) {
	t.Helper()

	ini := filepath.Join(root, "versions", "8.4", "php.ini")
	if err := os.WriteFile(ini, []byte(readText(t, ini)+"memory_limit = 444M\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := phpv("ini", "set", "post_max_size", "30M", "--force"); got.code != 0 {
		t.Fatalf("phpv ini set post_max_size 30M --force = %+v, want exit 0", got)
	}

	if got := settingOf(t, root, "8.4", "memory_limit"); got == "444M" {
		t.Errorf("PHP 8.4 reads the hand-edited memory_limit %q after --force, want phpv to have overwritten it", got)
	}
}

// assertImportKeepsTheEdits runs phpv ini import after the hand edit of the
// php.ini of 8.5, which edited holds, and fails the test unless PHP lists gd
// and reads the hand-edited memory_limit, and the backup holds the edited
// file.
func assertImportKeepsTheEdits(t *testing.T, phpv func(args ...string) run, root, edited string) {
	t.Helper()

	backup := filepath.Join(root, "versions", "8.5", "php.ini.phpv-bak")
	assertDocument(t, phpv, []string{"ini", "import"}, map[string]any{"versions": []any{map[string]any{
		"version": "8.5",
		"imported": []any{
			map[string]any{"kind": "extension", "name": "gd", "value": "on"},
			map[string]any{"kind": "setting", "name": "memory_limit", "value": "333M"},
		},
		"left_out": []any{},
		"backup":   backup,
		"written":  true,
		"error":    nil,
	}}})
	assertGD(t, root, map[string]bool{"7.4": false, "8.4": false, "8.5": true})

	if got := settingOf(t, root, "8.5", "memory_limit"); got != "333M" {
		t.Errorf("PHP 8.5 reads memory_limit = %q after phpv ini import, want the hand-edited 333M", got)
	}

	if got := readText(t, backup); got != edited {
		t.Errorf("php.ini.phpv-bak of 8.5 = %q, want the php.ini as it was edited: %q", got, edited)
	}
}

// settingOf returns the value that the PHP of minor in root, with its
// php.ini, reads for directive.
func settingOf(t *testing.T, root, minor, directive string) string {
	t.Helper()

	folder := filepath.Join(root, "versions", minor)

	settings, err := phpexec.New(filepath.Join(folder, "php.exe")).Settings(t.Context(), filepath.Join(folder, "php.ini"))
	if err != nil {
		t.Fatalf("read the settings of PHP in %s: %v", folder, err)
	}

	return settings[directive]
}

// commentedLayer returns a global layer that holds the extensions and the
// settings of writeRealLayer, with comments of its own, and memory_limit as
// its first setting.
func commentedLayer() string {
	var layer strings.Builder

	layer.WriteString("# The layer of every PHP of mine.\n\n[extensions]\n# the ones I always need\n")

	for _, extension := range realExtensions() {
		fmt.Fprintf(&layer, "%s = true\n", extension)
	}

	layer.WriteString("\n[settings]\n# how much memory a script may use\nmemory_limit = \"128M\" # per script\n" + realSettings)

	return layer.String()
}

// readText returns the text of the file name, and fails the test when it
// cannot read it.
func readText(t *testing.T, name string) string {
	t.Helper()

	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

// installRealVersions installs 8.4, which phpv makes active, 8.5 and 7.4,
// and returns the patch of each.
func installRealVersions(t *testing.T, phpv func(args ...string) run, root string) map[string]string {
	t.Helper()

	return map[string]string{
		"8.4": installReal(t, phpv, root, "8.4", true),
		"8.5": installReal(t, phpv, root, "8.5", false),
		"7.4": installReal(t, phpv, root, "7.4", false),
	}
}

// writingOf returns the document of a phpv ext command that turned gd to
// state in layer and wrote the php.ini of each of minors, which skips gd
// when it turns it on in a build with no DLL for it, and has a notice of each
// such skip. An extension that php.exe has built in is no skip.
func writingOf(layer, state string, minors ...string) map[string]any {
	written, notices := []any{}, []any{}

	for _, minor := range minors {
		skipped := []any{}
		if realBuilds()[minor].noGD && state == "on" {
			skipped = append(skipped, "gd")
			notices = append(notices, map[string]any{"code": "dll_missing", "name": "gd", "version": minor})
		}

		written = append(written, map[string]any{"version": minor, "written": true, "skipped": skipped, "backup": nil, "error": nil})
	}

	return map[string]any{
		"layer":     layer,
		"changed":   []any{map[string]any{"kind": "extension", "name": "gd", "value": state}},
		"unchanged": []any{},
		"versions":  written,
		"notices":   notices,
	}
}

// assertGD fails the test unless php -m of each PHP minor in root, with
// its php.ini, lists gd exactly when want says so.
func assertGD(t *testing.T, root string, want map[string]bool) {
	t.Helper()

	for minor, listed := range want {
		folder := filepath.Join(root, "versions", minor)

		modules, err := phpexec.New(filepath.Join(folder, "php.exe")).Modules(t.Context(), filepath.Join(folder, "php.ini"))
		if err != nil {
			t.Fatalf("php -m in %s: %v", folder, err)
		}

		if got := slices.Contains(modules, "gd"); got != listed {
			t.Errorf("php -m of PHP %s lists gd = %t, want %t; it lists %v", minor, got, listed, modules)
		}
	}
}

// writeRealLayer writes the global layer of the real end-to-end tests to
// root before the first install, which keeps it.
func writeRealLayer(t *testing.T, root string) {
	t.Helper()

	var layer strings.Builder

	layer.WriteString("[extensions]\n")

	for _, extension := range realExtensions() {
		fmt.Fprintf(&layer, "%s = true\n", extension)
	}

	layer.WriteString("\n[settings]\n" + realSettings)

	// phpv creates its folder private. The temporary folder of this machine
	// may let other accounts in, and phpv doctor would report that.
	if err := platform.CreatePrivateFolder(root); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(root, "config"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, "config", "global.toml"), []byte(layer.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

// realPHPV returns a run of phpv in-process with the real system
// functions of this machine, the phpv folder root, a PATH that holds only
// its current folder, and the PHP builds of downloadsURL. No run answers
// a question with yes: stdin is no terminal and no test passes --yes.
// Even so, the elevated run fails the test instead of starting the VC++
// installer.
func realPHPV(t *testing.T, root, downloadsURL string) func(args ...string) run {
	t.Helper()

	return realPHPVIn(t, root, downloadsURL, t.TempDir())
}

// realPHPVIn is realPHPV with project as the working folder of every run,
// where phpv sync reads the files of a Composer project. Each of
// tweaks changes the dependencies of every run before it starts, like the
// user environment that phpv setup needs.
func realPHPVIn(t *testing.T, root, downloadsURL, project string, tweaks ...func(*app.Deps)) func(args ...string) run {
	t.Helper()

	return func(args ...string) run {
		deps := realDeps(t, root, downloadsURL, project, args)

		for _, tweak := range tweaks {
			tweak(&deps)
		}

		return runDeps(deps)
	}
}

// realDeps returns the dependencies of a run of phpv with args, in the folder
// of project, with those of realPHPV.
func realDeps(t *testing.T, root, downloadsURL, project string, args []string) app.Deps {
	t.Helper()

	env := map[string]string{"PHPV_HOME": root, "PATH": filepath.Join(root, "current"), "PHPV_LANG": "en"}

	return app.Deps{
		Args:             args,
		Stdin:            strings.NewReader(""),
		Getenv:           func(name string) string { return env[name] },
		ProductVersion:   platform.ReadProductVersion,
		CheckVCRuntime:   platform.CheckSystemVCRuntime,
		HoldFile:         platform.HoldFile,
		VerifySignature:  platform.VerifySignature,
		OriginalFilename: platform.ReadOriginalFilename,
		RunElevated: func(path string, _ []string) (int, error) {
			t.Errorf("phpv ran %s as administrator: no real end-to-end test runs the VC++ installer", path)

			return 0, errors.New("the real end-to-end tests never run a program as administrator")
		},
		Sources: phpbuild.Sources{Downloads: downloadsURL},
		Getwd:   func() (string, error) { return project, nil },
	}
}

// runJSON runs phpv args --json and returns the object it prints. It
// fails the test unless phpv exits with 0 and prints nothing on stderr.
func runJSON(t *testing.T, phpv func(args ...string) run, args ...string) map[string]any {
	t.Helper()

	got := phpv(slices.Concat(args, []string{"--json"})...)

	var document map[string]any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv %s --json = exit %d, stdout %q, stderr %q, want exit 0, a JSON object and nothing on stderr: %v",
			strings.Join(args, " "), got.code, got.stdout, got.stderr, err)
	}

	return document
}

// assertDocument fails the test unless phpv args --json exits with 0 and
// prints want.
func assertDocument(t *testing.T, phpv func(args ...string) run, args []string, want map[string]any) {
	t.Helper()

	if diff := cmp.Diff(want, runJSON(t, phpv, args...)); diff != "" {
		t.Errorf("phpv %s --json (-want +got):\n%s", strings.Join(args, " "), diff)
	}
}

// installReal runs phpv install minor --json, checks what it prints, with
// no notice, and returns the installed patch.
func installReal(t *testing.T, phpv func(args ...string) run, root, minor string, active bool) string {
	t.Helper()

	got := runJSON(t, phpv, "install", minor)
	patch := patchOf(t, minor, got["patch"])
	assertRuntimeServes(t, "install "+minor, got["vc_runtime"])
	t.Logf("phpv install %s installed PHP %s, with the VC++ runtime %v", minor, patch, got["vc_runtime"])

	// The source is the zip of the patch, from whichever source served it.
	if source, _ := got["source"].(string); !strings.Contains(source, "/php-"+patch+"-nts-Win32-") {
		t.Errorf("phpv install %s --json gives the source %q, want the zip of %s", minor, source, patch)
	}

	want := map[string]any{
		"minor": minor, "patch": patch, "path": filepath.Join(root, "versions", minor), "source": got["source"],
		"already_installed": false, "repaired": false, "backup": nil, "active": active, "activated": active, "notices": []any{}, "vc_runtime": got["vc_runtime"],
		"composer": map[string]any{"outcome": "refused", "version": ""},
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("phpv install %s --json (-want +got):\n%s", minor, diff)
	}

	return patch
}

// patchOf returns value as a patch of minor, like 8.5.13, and fails the
// test when it is none.
func patchOf(t *testing.T, minor string, value any) string {
	t.Helper()

	patch, _ := value.(string)
	if !regexp.MustCompile(`^` + regexp.QuoteMeta(minor) + `\.\d+$`).MatchString(patch) {
		t.Fatalf("phpv printed the patch %v of PHP %s, want one like %s.13", value, minor, minor)
	}

	return patch
}

// assertRuntimeServes fails the test unless the vc_runtime of a phpv
// command says that Windows has the VC++ runtime that PHP needs, which a
// real PHP needs to start at all, so phpv offered nothing.
func assertRuntimeServes(t *testing.T, command string, value any) {
	t.Helper()

	vc, _ := value.(map[string]any)
	needed, _ := vc["needed"].(string)
	installed, _ := vc["installed"].(string)
	version := regexp.MustCompile(`^\d+\.\d+$`)

	if !version.MatchString(needed) || !version.MatchString(installed) || vc["enough"] != true || vc["outcome"] != "" {
		t.Errorf("phpv %s --json has the vc_runtime %v, want the runtime that PHP needs, the one Windows has, enough and no outcome", command, value)
	}
}
