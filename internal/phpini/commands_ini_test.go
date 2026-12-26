package phpini

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
)

func TestIniCommands_PathPrintsEachFileFromThePhpvFolder(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	tests := []struct {
		name   string
		args   []string
		active string
		lang   i18n.Lang
		want   []string
	}{
		{name: "no_active_version", args: []string{"ini", "path"}, lang: i18n.English, want: []string{
			"SETTINGS In " + filepath.ToSlash(h.Root()), "Your settings for every version config/global.toml",
		}},
		{name: "php_flag", args: []string{"ini", "path", "--php", "8.4"}, lang: i18n.English, want: []string{
			"SETTINGS In " + filepath.ToSlash(h.Root()), "Your settings for every version config/global.toml",
			"Your settings for PHP 8.4 config/8.4.toml", "php.ini that PHP 8.4 reads versions/8.4/php.ini",
		}},
		{name: "active_version_in_spanish", args: []string{"ini", "path"}, active: "8.5", lang: "es", want: []string{
			"AJUSTES En " + filepath.ToSlash(h.Root()), "Tus ajustes de todas las versiones config/global.toml",
			"Tus ajustes de PHP 8.5 config/8.5.toml", "php.ini que lee PHP 8.5 versions/8.5/php.ini",
		}},
	}

	for _, tc := range tests {
		if tc.active != "" {
			activate(t, h, tc.active)
		}

		got := runCommand(t, tc.lang, s, tc.args...)
		if diff := cmp.Diff(strings.Join(tc.want, " "), shownText(got.stdout)); diff != "" || got.code != 0 || got.stderr != "" {
			t.Errorf("phpv %v (%s) = %+v (-want +got):\n%s", tc.args, tc.name, got, diff)
		}
	}
}

// shownText returns what output shows as one line, so a path that wraps
// reads the same: its words, without the dots of the leader lines, and every
// path with the slashes of Linux.
func shownText(output string) string {
	words := strings.Fields(filepath.ToSlash(consoletest.Shown(output)))

	return strings.Join(slices.DeleteFunc(words, func(word string) bool { return strings.Trim(word, ".") == "" }), " ")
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

	wantGet := map[string]any{"directive": "nosuch.directive", "version": "8.5", "value": "1", "layer": "global", "known": false, "notices": []any{}}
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
				stderr: consoletest.ErrorBlock("extension_dir is set by phpv itself, so your settings cannot change it", "Each version loads its extensions from the ext folder beside its php.exe"),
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
				stderr: consoletest.ErrorBlock("You did not set nosuch.directive and PHP 8.5 does not know it", "Check the spelling, or turn on the extension that adds the directive"),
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
	if text := consoletest.Collapsed(forced.stdout); forced.code != 0 || !strings.Contains(text, "php.ini of 8.4 0 ms DONE") ||
		!strings.Contains(text, "php.ini of 8.5 0 ms DONE") {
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
	for _, want := range []string{"Print the value PHP uses for a directive", "Set a directive in your settings", "Take a directive out of your settings", "Print where your settings", "--php"} {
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

func TestIniCommands_UnsetSaysTheValueThatLeftYourSettings(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "8.5", "[settings]\nmemory_limit = \"512M\"\n")

	assertInOrder(t, runCommand(t, "en", s, "ini", "unset", "memory_limit", "--php", "8.5"), "memory_limit 512M → removed DONE")
	assertInOrder(t, runCommand(t, "en", s, "ini", "unset", "memory_limit", "--php", "8.5"), "memory_limit ALREADY SO")
}

func TestIniCommands_GetOfADirectiveThatNobodySetNamesNoFile(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	got := runCommand(t, "en", s, "ini", "get", "memory_limit", "--php", "8.5")
	assertInOrder(t, got, "Set by PHP 8.5 by default")

	if strings.Contains(got.stdout, ".toml") {
		t.Errorf("phpv ini get of a directive that nobody set = %q, want it to name no file", got.stdout)
	}
}
