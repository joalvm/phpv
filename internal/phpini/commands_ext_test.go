package phpini

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

func TestExtCommands_JSONPrintsTheWritingDocumentAndNoNoticeOnStderr(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	got := runCommand(t, "en", s, "ext", "enable", "opcache", "--json")

	want := map[string]any{
		"layer":     "global",
		"changed":   []any{map[string]any{"kind": "extension", "name": "opcache", "value": "on"}},
		"unchanged": []any{},
		"versions": []any{
			map[string]any{"version": "8.4", "written": true, "skipped": []any{}, "backup": nil, "error": nil},
			map[string]any{"version": "8.5", "written": true, "skipped": []any{"opcache"}, "backup": nil, "error": nil},
		},
		"notices": []any{map[string]any{"code": "dll_missing", "name": "opcache", "version": "8.5"}},
	}

	var document map[string]any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || got.stderr != "" || got.code != 0 {
		t.Fatalf("phpv ext enable opcache --json = %+v, %v, want exit 0, one JSON document and nothing on stderr", got, err)
	}

	if diff := cmp.Diff(want, document); diff != "" {
		t.Errorf("phpv ext enable opcache --json (-want +got):\n%s", diff)
	}

	notice := runCommand(t, "en", s, "ext", "disable", "opcache", "--php", "8.5", "--json")

	var second struct {
		Layer   string
		Notices []map[string]string
	}
	if err := json.Unmarshal([]byte(notice.stdout), &second); err != nil || notice.stderr != "" {
		t.Fatalf("phpv ext disable opcache --php 8.5 --json = %+v, %v, want one JSON document and nothing on stderr", notice, err)
	}

	wantNotices := []map[string]string{{"code": "dll_missing", "name": "opcache", "version": "8.5"}}
	if diff := cmp.Diff(wantNotices, second.Notices); second.Layer != "8.5" || diff != "" {
		t.Errorf("phpv ext disable opcache --php 8.5 --json layer %q, notices (-want +got):\n%s", second.Layer, diff)
	}
}

func TestExtCommands_ExitWithTheCodeOfTheirError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want commandRun
	}{
		{
			name: "enable_without_a_name",
			args: []string{"ext", "enable"},
			want: commandRun{
				stderr: consoletest.ErrorBlock("The number of arguments of \"phpv ext enable\" must be at least 1", "Run phpv ext enable --help"),
				code:   2,
			},
		},
		{
			name: "a_name_with_a_space",
			args: []string{"ext", "enable", "g d"},
			want: commandRun{
				stderr: consoletest.ErrorBlock("\"g d\" is not a valid name", "A name takes only letters, digits, _, . and -"),
				code:   2,
			},
		},
		{
			name: "an_extension_no_version_has",
			args: []string{"ext", "enable", "nosuch"},
			want: commandRun{
				stderr: consoletest.ErrorBlock("No installed version has php_nosuch.dll", "See the extensions that each version has with phpv ext list"),
				code:   1,
			},
		},
		{
			name: "a_version_that_is_not_installed",
			args: []string{"ext", "disable", "gd", "--php", "8.3"},
			want: commandRun{stderr: consoletest.ErrorBlock("PHP 8.3 is not installed", "Install it with phpv install 8.3"), code: 1},
		},
		{
			name: "an_extension_every_version_builds_in",
			args: []string{"ext", "disable", "json"},
			want: commandRun{
				stderr: consoletest.ErrorBlock("In PHP 8.4 and 8.5, json is built in, so your settings cannot turn it off", "See what each PHP loads with `phpv ext list json`"),
				code:   1,
			},
		},
		{
			name: "a_version_without_the_dll",
			args: []string{"ext", "enable", "opcache", "--php", "8.5"},
			want: commandRun{
				stderr: consoletest.ErrorBlock("PHP 8.5 has no php_opcache.dll, so your settings for that version cannot turn that extension on", "Choose a version that has php_opcache.dll, or run `phpv ext disable opcache --php 8.5` to turn it off in that version"),
				code:   1,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			before := snapshot(t, h.Root())

			if got := runCommand(t, "en", s, tc.args...); got != tc.want {
				t.Errorf("phpv %v = %+v, want %+v", tc.args, got, tc.want)
			}

			assertNothingWritten(t, h, before)
		})
	}
}

func TestExtCommands_AHandEditedPHPIniStopsThemUnlessForced(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})
	_ = editByHand(t, h, map[string]func([]byte) []byte{"8.5": func(text []byte) []byte { return append(text, "memory_limit = 1G\n"...) }})

	before := snapshot(t, h.Root())

	got := runCommand(t, "en", s, "ext", "enable", "gd")

	want := commandRun{
		stderr: consoletest.ErrorBlock("Someone edited the php.ini of PHP 8.5 by hand", "Keep the edits with phpv ini import, or run the command again with --force, which replaces the php.ini and keeps a copy of it"),
		code:   1,
	}
	if got != want {
		t.Errorf("phpv ext enable gd after an edit by hand = %+v, want %+v", got, want)
	}

	assertNothingWritten(t, h, before)

	forced := runCommand(t, "en", s, "ext", "enable", "gd", "--force")
	if text := consoletest.Collapsed(forced.stdout); forced.code != 0 || forced.stderr != "" || !strings.Contains(text, "gd TURNED ON") ||
		!strings.Contains(text, "php.ini of 8.5 0 ms DONE") {
		t.Errorf("phpv ext enable gd --force = %+v, want exit 0, gd turned on and the php.ini of 8.5 written", forced)
	}

	assertWrittenWithGD(t, iniPath(t, h, "8.5"))
}

func TestExtCommands_ALayerThatBreaksARuleNamesTheFileTheKeyAndTheRule(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	putLayer(t, h.GlobalLayerPath(), "[extensions]\ngd = \"yes\"\n")

	want := commandRun{
		stderr: consoletest.ErrorBlock("Tus ajustes en "+h.GlobalLayerPath()+" no se pueden usar en \"gd\": una extensión es true o false", "Corrige el archivo, o muévelo, y vuelve a ejecutar el comando"),
		code:   1,
	}
	if got := runCommand(t, "es", s, "ext", "enable", "gd"); got != want {
		t.Errorf("phpv ext enable gd with gd = \"yes\" in the global layer = %+v, want %+v", got, want)
	}
}

func TestExtCommands_HelpListsTheCommandsAndTheirFlags(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	group := runCommand(t, "en", s, "ext", "--help")
	for _, want := range []string{"Turn extensions on", "Turn extensions off", "--php"} {
		if !strings.Contains(group.stdout, want) {
			t.Errorf("phpv ext --help = %q, want it to hold %q", group.stdout, want)
		}
	}

	if strings.Contains(group.stdout, "reset") {
		t.Errorf("phpv ext --help = %q, want no word about reset", group.stdout)
	}

	command := runCommand(t, "es", s, "ext", "enable", "--help")
	for _, want := range []string{"phpv ext enable gd activa gd", "--php", "--force", "Sobrescribe un php.ini editado a mano"} {
		if !strings.Contains(command.stdout, want) {
			t.Errorf("phpv ext enable --help = %q, want it to hold %q", command.stdout, want)
		}
	}
}

func TestExtCommands_AnEmptyVersionIsNotAVersion(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	got := runCommand(t, "en", s, "ext", "enable", "gd", "--php", "")
	if got.code == 0 || got.stdout != "" {
		t.Errorf("phpv ext enable gd --php \"\" = %+v, want it to fail with nothing on stdout", got)
	}
}

func TestExtCommands_ResetIsNotACommand(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	before := snapshot(t, h.Root())

	got := runCommand(t, "en", s, "ext", "reset", "gd")
	if got.code != 2 || got.stdout != "" || !strings.Contains(got.stderr, "reset") {
		t.Errorf("phpv ext reset gd = %+v, want exit 2, nothing on stdout and an error that names reset", got)
	}

	assertNothingWritten(t, h, before)
}

func TestExtCommands_AVersionLayerGivesTheExtensionBackToTheGlobalLayerAndSaysSo(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "[extensions]\ngd = true\n")
	writeLayerFile(t, h, "8.4", "[extensions]\ngd = false\n")

	got := runCommand(t, "en", s, "ext", "enable", "gd", "--php", "8.4", "--json")

	var document struct {
		Layer   string
		Changed []struct{ Name, Value string }
	}
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv ext enable gd --php 8.4 --json = %+v, %v, want exit 0 and one JSON document", got, err)
	}

	want := []struct{ Name, Value string }{{Name: "gd", Value: "on"}}
	if diff := cmp.Diff(want, document.Changed); document.Layer != "8.4" || diff != "" {
		t.Errorf("phpv ext enable gd --php 8.4 --json layer %q, changed (-want +got):\n%s", document.Layer, diff)
	}

	if diff := cmp.Diff(map[string]bool{}, versionLayer(t, h, "8.4").Extensions, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("layer of 8.4 after phpv ext enable gd --php 8.4 (-want +got):\n%s", diff)
	}
}

func TestExtCommands_ANameThatLeavesTheSettingsOfAVersionSaysWhatWasAsked(t *testing.T) {
	t.Parallel()

	tests := []struct {
		verb, every, one, want string
	}{
		{verb: "enable", every: "true", one: "false", want: "gd TURNED ON"},
		{verb: "disable", every: "false", one: "true", want: "gd TURNED OFF"},
	}

	for _, tc := range tests {
		t.Run(tc.verb, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			writeLayerFile(t, h, "", "[extensions]\ngd = "+tc.every+"\n")
			writeLayerFile(t, h, "8.5", "[extensions]\ngd = "+tc.one+"\n")

			assertInOrder(t, runCommand(t, "en", s, "ext", tc.verb, "gd", "--php", "8.5"), tc.want)

			if layer := string(readFile(t, filepath.Join(filepath.Dir(h.GlobalLayerPath()), "8.5.toml"))); strings.Contains(layer, "gd") {
				t.Errorf("the settings of 8.5 = %q, want them without gd, which every version already gives", layer)
			}
		})
	}
}
