package phpini

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
)

// handEditedBoth returns a service whose php.ini of 8.4 has hand edits that
// phpv ini import takes, a path extension and the extension_dir that it
// leaves out, and whose php.ini of 8.5 has none. It returns the home too.
func handEditedBoth(t *testing.T) (home.Home, *Service) {
	t.Helper()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	handEdit(t, h, "8.4", func(text string) string {
		text = strings.Replace(text, ";extension=gd", "extension=gd", 1)
		text = strings.Replace(text, "memory_limit = 512M", "memory_limit = 1G", 1)

		return text + "extension=C:\\php\\ext\\php_x.dll\n"
	})

	return h, s
}

func TestIniCommands_ImportPrintsItsDocument(t *testing.T) {
	t.Parallel()

	h, s := handEditedBoth(t)

	got := runCommand(t, "en", s, "ini", "import", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv ini import --json = code %d, stderr %q, want code 0 and no stderr", got.code, got.stderr)
	}

	backup := backupOf(t, h, "8.4")
	want := map[string]any{"versions": []any{map[string]any{
		"version": "8.4",
		"imported": []any{
			map[string]any{"kind": "extension", "name": "gd", "value": "on"},
			map[string]any{"kind": "setting", "name": "memory_limit", "value": "1G"},
		},
		"left_out": []any{map[string]any{"name": `C:\php\ext\php_x.dll`, "reason": "path"}},
		"backup":   backup,
		"written":  true,
		"error":    nil,
	}}}

	var document map[string]any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("stdout %q is no JSON: %v", got.stdout, err)
	}

	if diff := cmp.Diff(want, document); diff != "" {
		t.Errorf("phpv ini import --json document (-want +got):\n%s", diff)
	}
}

func TestIniCommands_ImportPrintsNoVersionsAsAnEmptyList(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	got := runCommand(t, "en", s, "ini", "import", "--json")

	var document map[string]any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("stdout %q is no JSON: %v", got.stdout, err)
	}

	if diff := cmp.Diff(map[string]any{"versions": []any{}}, document); diff != "" {
		t.Errorf("phpv ini import --json document with every php.ini current (-want +got):\n%s", diff)
	}
}

func TestIniCommands_ImportPrintsAnUntouchedVersionWithNoBackup(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	got := runCommand(t, "en", s, "ini", "import", "--php", "8.5", "--json")

	var document map[string]any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("stdout %q is no JSON: %v", got.stdout, err)
	}

	want := map[string]any{"versions": []any{map[string]any{
		"version": "8.5", "imported": []any{}, "left_out": []any{}, "backup": nil, "written": false, "error": nil,
	}}}
	if diff := cmp.Diff(want, document); diff != "" {
		t.Errorf("phpv ini import --php 8.5 --json document (-want +got):\n%s", diff)
	}
}

func TestIniCommands_ImportExitsWithTheCodeOfItsError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		args   []string
		setup  func(*testing.T, home.Home)
		code   int
		stderr string
	}{
		{name: "version_not_installed", args: []string{"ini", "import", "--php", "8.3"}, code: 1, stderr: "PHP 8.3 is not installed"},
		{name: "an_argument", args: []string{"ini", "import", "8.4"}, code: 2, stderr: "must be 0"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, s := newTestService(t)

			got := runCommand(t, "en", s, tc.args...)
			if got.code != tc.code || got.stdout != "" || !strings.Contains(got.stderr, tc.stderr) {
				t.Errorf("phpv %s = code %d, stdout %q, stderr %q, want code %d, no stdout, and %q in stderr", strings.Join(tc.args, " "), got.code, got.stdout, got.stderr, tc.code, tc.stderr)
			}
		})
	}
}

func TestIniCommands_ImportNamesPHPsLineWhenItsStartupCheckFails(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})
	handEdit(t, h, "8.5", appendLines("phpv_test.startup_error = broken on purpose\n"))

	got := runCommand(t, "en", s, "ini", "import")
	if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "broken on purpose") || !strings.Contains(got.stderr, "8.5") {
		t.Errorf("phpv ini import = code %d, stdout %q, stderr %q, want code 1, no stdout, and 8.5 with the line of PHP in stderr", got.code, got.stdout, got.stderr)
	}
}

func TestIniCommands_ImportIsInTheHelpOfIni(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	got := runCommand(t, "en", s, "ini", "--help")
	if !strings.Contains(got.stdout, "import") || !strings.Contains(got.stdout, "Move hand edits of php.ini into your settings") {
		t.Errorf("phpv ini --help = %q, want the import command with its short text", got.stdout)
	}
}

func TestIniCommands_ImportSaysWhatEachVersionGaveToYourSettings(t *testing.T) {
	t.Parallel()

	const (
		searching = "INFO Looking for hand edits in each php.ini."
		late      = "[settings]\nmemory_limit = \"256M\"\n"
	)

	gdOn := func(text string) string { return strings.Replace(text, ";extension=gd", "extension=gd", 1) }
	edited := func(minor string, edit func(string) string) func(*testing.T, home.Home) {
		return func(t *testing.T, h home.Home) {
			t.Helper()
			handEdit(t, h, minor, edit)
		}
	}
	lateIn84 := func(t *testing.T, h home.Home) {
		t.Helper()
		writeLayerFile(t, h, "8.4", late)
	}

	tests := []struct {
		name  string
		setup func(*testing.T, home.Home)
		args  []string
		want  []string
	}{
		{
			name:  "an_extension_moved",
			setup: edited("8.4", gdOn),
			want: []string{
				searching, "PHP 8.4 gd DONE", "PHP 8.5 no hand edits SKIPPED",
				"DONE 1 change moved into your settings for PHP 8.4.", "The old php.ini is saved as versions",
			},
		},
		{
			name:  "names_that_do_not_fit",
			setup: edited("8.4", appendLines("display_errors = Off\nmax_execution_time = 90\nupload_max_filesize = 64M\npost_max_size = 64M\n")),
			want:  []string{"PHP 8.4 4 changes DONE", "DONE 4 directives moved into your settings for PHP 8.4."},
		},
		{
			name:  "only_entries_left_out",
			setup: edited("8.4", appendLines("extension=C:\\php\\ext\\php_x.dll\n")),
			want: []string{
				"PHP 8.4 nothing moved into your settings DONE", "PHP 8.5 no hand edits SKIPPED",
				"WARNING", "php_x.dll", "DONE Nothing moved into your settings.", "The old php.ini is saved as versions",
			},
		},
		{
			name: "no_hand_edits",
			want: []string{
				searching, "PHP 8.4 no hand edits SKIPPED", "PHP 8.5 no hand edits SKIPPED",
				"DONE No php.ini has hand edits, so there is nothing to import.",
			},
		},
		{
			name:  "one_late_and_none_edited",
			setup: lateIn84,
			want: []string{
				"PHP 8.4 up to date with your settings DONE", "PHP 8.5 no hand edits SKIPPED",
				"DONE 1 php.ini file is up to date with your settings now.",
			},
		},
		{
			name: "one_late_and_one_edited",
			setup: func(t *testing.T, h home.Home) {
				t.Helper()
				lateIn84(t, h)
				handEdit(t, h, "8.5", gdOn)
			},
			want: []string{"PHP 8.4 up to date with your settings DONE", "PHP 8.5 gd DONE", "DONE 1 change moved into your settings for PHP 8.5."},
		},
		{
			name: "one_version",
			args: []string{"--php", "8.5"},
			want: []string{"INFO Looking for hand edits in the php.ini of PHP 8.5.", "PHP 8.5 no hand edits SKIPPED", "DONE No php.ini has hand edits"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			applyOK(t, s, memoryLimit(), ApplyOptions{})

			if tc.setup != nil {
				tc.setup(t, h)
			}

			got := runCommand(t, "en", s, append([]string{"ini", "import"}, tc.args...)...)
			assertInOrder(t, got, tc.want...)

			if tc.args != nil && strings.Contains(got.stdout, "PHP 8.4") {
				t.Errorf("phpv ini import --php 8.5 = %q, want no row of another version", got.stdout)
			}
		})
	}
}

// assertInOrder fails unless got ended well and its stdout says each of want,
// in order.
func assertInOrder(t *testing.T, got commandRun, want ...string) {
	t.Helper()

	rest := consoletest.Collapsed(got.stdout)

	for _, text := range want {
		at := strings.Index(rest, text)
		if got.code != 0 || at < 0 {
			t.Errorf("exit %d, stdout %q, stderr %q, want exit 0 and %q after the ones before it", got.code, got.stdout, got.stderr, text)

			return
		}

		rest = rest[at+len(text):]
	}
}
