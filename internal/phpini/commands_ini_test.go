package phpini

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
)

func TestIniCommands_PrintEachResultInTheUsersLanguage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		lang i18n.Lang
		args []string
		want commandRun
	}{
		{
			name: "set_in_the_global_layer", lang: "en", args: []string{"ini", "set", "memory_limit", "512M"},
			want: ran("memory_limit: set to \"512M\" in the global layer\nphp.ini regenerated: 8.4, 8.5\n", ""),
		},
		{
			name: "set_in_the_layer_of_a_version", lang: "en", args: []string{"ini", "set", "memory_limit", "1G", "--php", "8.5"},
			want: ran("memory_limit: set to \"1G\" in the layer of PHP 8.5\nphp.ini regenerated: 8.5\n", ""),
		},
		{
			name: "set_in_spanish", lang: "es", args: []string{"ini", "set", "memory_limit", "512M"},
			want: ran("memory_limit: valor \"512M\" en la capa global\nphp.ini regenerado: 8.4, 8.5\n", ""),
		},
		{
			name: "set_a_directive_no_php_knows", lang: "en", args: []string{"ini", "set", "nosuch.directive", "1"},
			want: ran("nosuch.directive: set to \"1\" in the global layer\nphp.ini regenerated: 8.4, 8.5\n",
				"No PHP that this change reaches knows nosuch.directive: phpv writes it all the same, "+
					"as an extension that is not on yet may add it.\n"),
		},
		{
			name: "set_a_directive_no_php_knows_in_spanish", lang: "es", args: []string{"ini", "set", "nosuch.directive", "1"},
			want: ran("nosuch.directive: valor \"1\" en la capa global\nphp.ini regenerado: 8.4, 8.5\n",
				"Ningún PHP al que llega este cambio conoce nosuch.directive: phpv la escribe de todos modos, "+
					"porque una extensión que aún no está activa puede añadirla.\n"),
		},
		{
			name: "unset_a_directive_the_layer_lacks_with_no_php_ini", lang: "en", args: []string{"ini", "unset", "memory_limit"},
			want: ran("memory_limit: unchanged in the global layer\nphp.ini regenerated: 8.4, 8.5\n", ""),
		},
		{
			name: "get_from_the_base", lang: "en", args: []string{"ini", "get", "memory_limit", "--php", "8.5"},
			want: ran("memory_limit = 128M (set by the base php.ini of the build)\n", ""),
		},
		{
			name: "get_an_empty_value", lang: "en", args: []string{"ini", "get", "error_log", "--php", "8.5"},
			want: ran("error_log = \"\" (set by the base php.ini of the build)\n", ""),
		},
		{
			name: "get_in_spanish", lang: "es", args: []string{"ini", "get", "memory_limit", "--php", "8.5"},
			want: ran("memory_limit = 128M (fijada por la base php.ini de la compilación)\n", ""),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, s := newTestService(t)

			if diff := cmp.Diff(tc.want, runCommand(t, tc.lang, s, tc.args...), cmp.AllowUnexported(commandRun{})); diff != "" {
				t.Errorf("phpv %v (-want +got):\n%s", tc.args, diff)
			}
		})
	}
}

func TestIniCommands_GetNamesTheLayerThatSetsTheValue(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	for _, args := range [][]string{
		{"ini", "set", "memory_limit", "512M"},
		{"ini", "set", "post_max_size", "30M", "--php", "8.5"},
		{"ini", "set", "nosuch.directive", "1"},
	} {
		if got := runCommand(t, "en", s, args...); got.code != 0 {
			t.Fatalf("phpv %v = %+v, want exit 0", args, got)
		}
	}

	tests := []struct {
		args []string
		want commandRun
	}{
		{[]string{"ini", "get", "memory_limit", "--php", "8.5"}, ran("memory_limit = 512M (set by the global layer)\n", "")},
		{[]string{"ini", "get", "post_max_size", "--php", "8.5"}, ran("post_max_size = 30M (set by the layer of PHP 8.5)\n", "")},
		{
			[]string{"ini", "get", "nosuch.directive", "--php", "8.4"},
			ran("nosuch.directive = 1 (set by the global layer)\n",
				"PHP 8.4 does not know nosuch.directive, which a layer sets: PHP does not use it until an extension that adds it is on.\n"),
		},
	}

	for _, tc := range tests {
		if diff := cmp.Diff(tc.want, runCommand(t, "en", s, tc.args...), cmp.AllowUnexported(commandRun{})); diff != "" {
			t.Errorf("phpv %v (-want +got):\n%s", tc.args, diff)
		}
	}
}

func TestIniCommands_PathPrintsEachPathWithItsName(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	layer, err := h.LayerPath("8.5")
	if err != nil {
		t.Fatal(err)
	}

	if got, want := runCommand(t, "en", s, "ini", "path"), ran("global layer: "+h.GlobalLayerPath()+"\n", ""); got != want {
		t.Errorf("phpv ini path with no active version = %+v, want %+v", got, want)
	}

	en := "global layer: " + h.GlobalLayerPath() + "\nlayer of PHP 8.5: " + layer + "\nphp.ini of PHP 8.5: " + iniPath(t, h, "8.5") + "\n"
	if got, want := runCommand(t, "en", s, "ini", "path", "--php", "8.5"), ran(en, ""); got != want {
		t.Errorf("phpv ini path --php 8.5 = %+v, want %+v", got, want)
	}

	activate(t, h, "8.5")

	es := "capa global: " + h.GlobalLayerPath() + "\ncapa de PHP 8.5: " + layer + "\nphp.ini de PHP 8.5: " + iniPath(t, h, "8.5") + "\n"
	if got, want := runCommand(t, "es", s, "ini", "path"), ran(es, ""); got != want {
		t.Errorf("phpv ini path with 8.5 active, in Spanish = %+v, want %+v", got, want)
	}
}

// jsonOf runs phpv args --json and returns the document it prints as a T.
// It fails the test unless phpv exits with 0, prints one document and
// prints nothing on stderr.
func jsonOf[T any](t *testing.T, s *Service, args ...string) T {
	t.Helper()

	got := runCommand(t, "en", s, append(args, "--json")...)

	var document T
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || got.stderr != "" || got.code != 0 {
		t.Fatalf("phpv %v --json = %+v, %v, want exit 0, one JSON document and nothing on stderr", args, got, err)
	}

	return document
}

func TestIniCommands_SetAndUnsetPrintTheWritingDocument(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	want := Writing{
		Layer:     "global",
		Changed:   []ChangedName{changedSetting("nosuch.directive", new("1"))},
		Unchanged: []string{},
		Versions:  regenerated("8.4", "8.5"),
		Notices:   []Notice{{Code: NoticeDirectiveUnknown, Name: "nosuch.directive", Version: ""}},
	}

	if diff := cmp.Diff(want, jsonOf[Writing](t, s, "ini", "set", "nosuch.directive", "1")); diff != "" {
		t.Errorf("phpv ini set --json (-want +got):\n%s", diff)
	}

	wantUnset := Writing{
		Layer:     "8.4",
		Changed:   []ChangedName{},
		Unchanged: []string{"nosuch.directive"},
		Versions:  []RegeneratedVersion{},
		Notices:   []Notice{},
	}

	if diff := cmp.Diff(wantUnset, jsonOf[Writing](t, s, "ini", "unset", "nosuch.directive", "--php", "8.4")); diff != "" {
		t.Errorf("phpv ini unset --php 8.4 --json (-want +got):\n%s", diff)
	}
}

func TestIniCommands_GetAndPathPrintTheirDocuments(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	setOK(t, s, directive("", "nosuch.directive", "1"))

	wantGet := map[string]any{"directive": "nosuch.directive", "version": "8.5", "value": "1", "layer": "global", "known": false}
	if diff := cmp.Diff(wantGet, jsonOf[map[string]any](t, s, "ini", "get", "nosuch.directive", "--php", "8.5")); diff != "" {
		t.Errorf("phpv ini get --json (-want +got):\n%s", diff)
	}

	wantPath := map[string]any{"global_layer": h.GlobalLayerPath(), "version": nil, "version_layer": nil, "php_ini": nil}
	if diff := cmp.Diff(wantPath, jsonOf[map[string]any](t, s, "ini", "path")); diff != "" {
		t.Errorf("phpv ini path --json (-want +got):\n%s", diff)
	}
}

func TestIniCommands_ExitWithTheCodeOfTheirError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want commandRun
	}{
		{
			name: "set_without_a_value",
			args: []string{"ini", "set", "memory_limit"},
			want: commandRun{stderr: consoletest.ErrorBlock("The number of arguments of \"phpv ini set\" must be 2", "Run phpv ini set --help"), code: 2},
		},
		{
			name: "unset_with_two_names",
			args: []string{"ini", "unset", "a", "b"},
			want: commandRun{stderr: consoletest.ErrorBlock("The number of arguments of \"phpv ini unset\" must be 1", "Run phpv ini unset --help"), code: 2},
		},
		{
			name: "get_without_a_name",
			args: []string{"ini", "get"},
			want: commandRun{stderr: consoletest.ErrorBlock("The number of arguments of \"phpv ini get\" must be 1", "Run phpv ini get --help"), code: 2},
		},
		{
			name: "path_with_an_argument",
			args: []string{"ini", "path", "x"},
			want: commandRun{stderr: consoletest.ErrorBlock("The number of arguments of \"phpv ini path\" must be 0", "Run phpv ini path --help"), code: 2},
		},
		{
			name: "a_name_with_a_space",
			args: []string{"ini", "set", "memory limit", "1"},
			want: commandRun{stderr: consoletest.ErrorBlock("\"memory limit\" is not a valid name", "A name takes only letters, digits, _, . and -"), code: 2},
		},
		{
			name: "a_value_with_a_double_quote",
			args: []string{"ini", "set", "error_log", `a"b`},
			want: commandRun{
				stderr: consoletest.ErrorBlock("The value of error_log cannot be used: a value cannot hold a double quote", "Give the value on one line, without a double quote"),
				code:   2,
			},
		},
		{
			name: "a_value_with_a_line_break",
			args: []string{"ini", "set", "error_log", "a\nb"},
			want: commandRun{
				stderr: consoletest.ErrorBlock("The value of error_log cannot be used: a value cannot hold a line break", "Give the value on one line, without a double quote"),
				code:   2,
			},
		},
		{
			name: "extension_dir",
			args: []string{"ini", "set", "extension_dir", "x"},
			want: commandRun{
				stderr: consoletest.ErrorBlock("extension_dir is set by phpv itself, so no layer can change it", "Each version loads its extensions from the ext folder beside its php.exe"),
				code:   1,
			},
		},
		{
			name: "a_version_that_is_not_installed",
			args: []string{"ini", "set", "memory_limit", "1", "--php", "8.3"},
			want: commandRun{stderr: consoletest.ErrorBlock("PHP 8.3 is not installed", "Install it with phpv install 8.3"), code: 1},
		},
		{
			name: "get_with_no_active_version",
			args: []string{"ini", "get", "memory_limit"},
			want: commandRun{
				stderr: consoletest.ErrorBlock("No PHP version is active", "Choose one with phpv use, like phpv use 8.5, or name a version with --php"),
				code:   1,
			},
		},
		{
			name: "get_a_directive_nobody_knows",
			args: []string{"ini", "get", "nosuch.directive", "--php", "8.5"},
			want: commandRun{
				stderr: consoletest.ErrorBlock("No layer sets nosuch.directive and PHP 8.5 does not know it", "Check the spelling, or turn on the extension that adds the directive"),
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

func TestIniCommands_APHPThatDoesNotRunNamesItsVersion(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	breakPHP(t, h, "8.4")

	want := commandRun{
		stderr: consoletest.ErrorBlock("PHP 8.4 did not run to read its modules and settings", "Run the php.exe of that version by hand to see what it prints, or install the version again"),
		code:   1,
	}

	for _, args := range [][]string{{"ini", "get", "memory_limit", "--php", "8.4"}, {"ini", "set", "memory_limit", "1G"}} {
		if got := runCommand(t, "en", s, args...); got != want {
			t.Errorf("phpv %v with a PHP of 8.4 that does not run = %+v, want %+v", args, got, want)
		}
	}
}

func TestIniCommands_AHandEditedPHPIniStopsThemUnlessForced(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	setOK(t, s, directive("", "memory_limit", "256M"))
	_ = editByHand(t, h, map[string]func([]byte) []byte{"8.5": func(text []byte) []byte { return append(text, "; mine\n"...) }})

	for _, args := range [][]string{{"ini", "set", "memory_limit", "512M"}, {"ini", "unset", "memory_limit"}} {
		got := runCommand(t, "en", s, args...)
		if got.code != 1 || !strings.Contains(got.stderr, "Someone edited the php.ini of PHP 8.5 by hand.") {
			t.Errorf("phpv %v after an edit by hand = %+v, want exit 1 and the php.ini named", args, got)
		}
	}

	forced := runCommand(t, "en", s, "ini", "set", "memory_limit", "512M", "--force")
	if forced.code != 0 || !strings.Contains(forced.stdout, "php.ini regenerated: 8.4, 8.5") {
		t.Errorf("phpv ini set memory_limit 512M --force = %+v, want exit 0 and both versions regenerated", forced)
	}
}

func TestIniCommands_AFailedStartupCheckNamesPHPsLine(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	before := snapshot(t, h.Root())

	got := runCommand(t, "en", s, "ini", "set", "phpv_test.startup_error", "broken")

	if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "PHP Startup: broken") {
		t.Errorf("phpv ini set phpv_test.startup_error broken = %+v, want exit 1 and the PHP Startup line", got)
	}

	assertNothingWritten(t, h, before)
}

func TestIniCommands_HelpListsTheCommandsAndTheirFlags(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	group := runCommand(t, "en", s, "ini", "--help")
	for _, want := range []string{"Print the value PHP uses for a directive", "Set a directive in a layer", "Take a directive out of a layer", "Print where the layers", "--php"} {
		if !strings.Contains(group.stdout, want) {
			t.Errorf("phpv ini --help = %q, want it to hold %q", group.stdout, want)
		}
	}

	command := runCommand(t, "es", s, "ini", "set", "--help")
	for _, want := range []string{"phpv ini set memory_limit 512M da ese valor", "--php", "--force", "Sobrescribe un php.ini editado a mano"} {
		if !strings.Contains(command.stdout, want) {
			t.Errorf("phpv ini set --help = %q, want it to hold %q", command.stdout, want)
		}
	}
}

func TestIniCommands_WithNoVersionInstalledTheFirstGlobalLayerAppears(t *testing.T) {
	t.Parallel()

	h := home.New(t.TempDir(), home.Options{LockWait: testLockWait, BusyWait: testBusyWait})
	s := New(h)

	got := runCommand(t, "en", s, "ini", "set", "memory_limit", "512M")
	if want := ran("memory_limit: set to \"512M\" in the global layer\n", ""); got != want {
		t.Errorf("phpv ini set memory_limit 512M with no version installed = %+v, want %+v", got, want)
	}
}
