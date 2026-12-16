package phpini

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
)

// run is what a command printed and exited with, as a want.
func ran(stdout, stderr string) commandRun {
	return commandRun{stdout: stdout, stderr: stderr}
}

func TestExtCommands_PrintEachChangeAndTheVersionsRegenerated(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		lang i18n.Lang
		// before runs these commands first.
		before [][]string
		args   []string
		want   commandRun
	}{
		{
			name: "enable",
			lang: "en",
			args: []string{"ext", "enable", "gd"},
			want: ran("gd: on in the global layer\nphp.ini regenerated: 8.4, 8.5\n", ""),
		},
		{
			name: "enable_in_spanish",
			lang: "es",
			args: []string{"ext", "enable", "gd"},
			want: ran("gd: activada en la capa global\nphp.ini regenerado: 8.4, 8.5\n", ""),
		},
		{
			name: "enable_what_a_version_lacks",
			lang: "en",
			args: []string{"ext", "enable", "opcache"},
			want: ran("opcache: on in the global layer\nphp.ini regenerated: 8.4, 8.5\n",
				"PHP 8.5 skips opcache, which the global layer turns on: its build has no php_opcache.dll.\n"),
		},
		{
			name: "disable_in_one_version",
			lang: "en",
			args: []string{"ext", "disable", "gd", "--php", "8.5"},
			want: ran("gd: off in the layer of PHP 8.5\nphp.ini regenerated: 8.5\n", ""),
		},
		{
			name: "disable_what_the_version_lacks",
			lang: "es",
			args: []string{"ext", "disable", "opcache", "--php", "8.5"},
			want: ran("opcache: desactivada en la capa de PHP 8.5\nphp.ini regenerado: 8.5\n",
				"PHP 8.5 no tiene php_opcache.dll: su capa desactiva la extensión de todos modos.\n"),
		},
		{
			name:   "reset",
			lang:   "en",
			before: [][]string{{"ext", "enable", "gd"}},
			args:   []string{"ext", "reset", "GD"},
			want:   ran("gd: inherits again in the global layer\nphp.ini regenerated: 8.4, 8.5\n", ""),
		},
		{
			name:   "reset_what_the_layer_lacks",
			lang:   "en",
			before: [][]string{{"ini", "set", "memory_limit", "512M"}},
			args:   []string{"ext", "reset", "gd"},
			want:   ran("gd: unchanged in the global layer\n", ""),
		},
		{
			name: "reset_what_the_layer_lacks_with_no_php_ini",
			lang: "en",
			args: []string{"ext", "reset", "gd"},
			want: ran("gd: unchanged in the global layer\nphp.ini regenerated: 8.4, 8.5\n", ""),
		},
		{
			name:   "one_change_and_one_unchanged_name",
			lang:   "es",
			before: [][]string{{"ext", "enable", "gd"}},
			args:   []string{"ext", "enable", "gd", "xdebug"},
			want:   ran("xdebug: activada en la capa global\ngd: sin cambios en la capa global\nphp.ini regenerado: 8.4, 8.5\n", ""),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, s := newTestService(t)

			for _, args := range tc.before {
				if got := runCommand(t, "en", s, args...); got.code != 0 {
					t.Fatalf("phpv %v = %+v, want exit 0", args, got)
				}
			}

			if got := runCommand(t, tc.lang, s, tc.args...); got != tc.want {
				t.Errorf("phpv %v = %+v, want %+v", tc.args, got, tc.want)
			}
		})
	}
}

func TestExtCommands_JSONPrintsTheWritingDocumentAndNoNoticeOnStderr(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	got := runCommand(t, "en", s, "ext", "enable", "opcache", "--json")

	want := map[string]any{
		"layer":     "global",
		"changed":   []any{map[string]any{"kind": "extension", "name": "opcache", "value": "on"}},
		"unchanged": []any{},
		"versions": []any{
			map[string]any{"version": "8.4", "written": true, "skipped": []any{}},
			map[string]any{"version": "8.5", "written": true, "skipped": []any{"opcache"}},
		},
		"notices": []any{},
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
			name: "reset_without_a_name",
			args: []string{"ext", "reset"},
			want: commandRun{
				stderr: consoletest.ErrorBlock("The number of arguments of \"phpv ext reset\" must be at least 1", "Run phpv ext reset --help"),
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
			name: "a_version_without_the_dll",
			args: []string{"ext", "enable", "opcache", "--php", "8.5"},
			want: commandRun{
				stderr: consoletest.ErrorBlock("PHP 8.5 has no php_opcache.dll, so its layer cannot turn that extension on", "Choose a version that has php_opcache.dll, or run phpv ext reset opcache --php 8.5 to leave it out of that layer"),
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
		stderr: consoletest.ErrorBlock("Someone edited the php.ini of PHP 8.5 by hand", "Keep the edits with phpv ini import, or run the command again with --force to overwrite them"),
		code:   1,
	}
	if got != want {
		t.Errorf("phpv ext enable gd after an edit by hand = %+v, want %+v", got, want)
	}

	assertNothingWritten(t, h, before)

	forced := runCommand(t, "en", s, "ext", "enable", "gd", "--force")
	if want := ran("gd: on in the global layer\nphp.ini regenerated: 8.4, 8.5\n", ""); forced != want {
		t.Errorf("phpv ext enable gd --force = %+v, want %+v", forced, want)
	}

	assertWrittenWithGD(t, iniPath(t, h, "8.5"))
}

func TestExtCommands_ALayerThatBreaksARuleNamesTheFileTheKeyAndTheRule(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	putLayer(t, h.GlobalLayerPath(), "[extensions]\ngd = \"yes\"\n")

	want := commandRun{
		stderr: consoletest.ErrorBlock("La capa "+h.GlobalLayerPath()+" no se puede usar en \"gd\": una extensión es true o false", "Corrige la capa, o muévela, y vuelve a ejecutar el comando"),
		code:   1,
	}
	if got := runCommand(t, "es", s, "ext", "enable", "gd"); got != want {
		t.Errorf("phpv ext enable gd with gd = \"yes\" in the global layer = %+v, want %+v", got, want)
	}
}

func TestExtCommands_AFailedStartupCheckNamesPHPsLine(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	putLayer(t, h.GlobalLayerPath(), "[settings]\n\"phpv_test.startup_error\" = \"broken on purpose\"\n")

	got := runCommand(t, "en", s, "ext", "enable", "gd")

	if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "\n  ERROR  PHP 8.4 does not start with its new php.ini:\n         ") ||
		!strings.Contains(got.stderr, "PHP Startup: broken on purpose") {
		t.Errorf("phpv ext enable gd with a layer that breaks startup = %+v, want exit 1 and PHP's line", got)
	}
}

func TestExtCommands_HelpListsTheCommandsAndTheirFlags(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	group := runCommand(t, "en", s, "ext", "--help")
	for _, want := range []string{"Turn extensions on", "Turn extensions off", "Make extensions follow the weaker layer again", "--php"} {
		if !strings.Contains(group.stdout, want) {
			t.Errorf("phpv ext --help = %q, want it to hold %q", group.stdout, want)
		}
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
