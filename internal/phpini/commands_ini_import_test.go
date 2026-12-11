package phpini

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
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

func TestIniCommands_ImportPrintsWhatMovedWhatStayedAndTheBackup(t *testing.T) {
	t.Parallel()

	tests := []struct {
		lang i18n.Lang
		want string
	}{
		{
			lang: "en",
			want: "moved into the layer of PHP 8.4: gd = true\n" +
				"moved into the layer of PHP 8.4: memory_limit = \"1G\"\n" +
				"left out of the layer of PHP 8.4: C:\\php\\ext\\php_x.dll, an extension given by its path, where a layer names extensions\n" +
				"the old php.ini of PHP 8.4 is saved as <backup>\n",
		},
		{
			lang: "es",
			want: "movido a la capa de PHP 8.4: gd = true\n" +
				"movido a la capa de PHP 8.4: memory_limit = \"1G\"\n" +
				"fuera de la capa de PHP 8.4: C:\\php\\ext\\php_x.dll, una extensión dada por su ruta, y una capa nombra las extensiones\n" +
				"el php.ini anterior de PHP 8.4 se guardó como <backup>\n",
		},
	}

	for _, tc := range tests {
		t.Run(string(tc.lang), func(t *testing.T) {
			t.Parallel()

			h, s := handEditedBoth(t)

			got := runCommand(t, tc.lang, s, "ini", "import")

			stdout := strings.ReplaceAll(got.stdout, backupOf(t, h, "8.4"), "<backup>")
			if got.code != 0 || got.stderr != "" || stdout != tc.want {
				t.Errorf("phpv ini import = code %d, stdout %q, stderr %q, want code 0, stdout %q, no stderr", got.code, stdout, got.stderr, tc.want)
			}
		})
	}
}

func TestIniCommands_ImportSaysThereIsNothingToImport(t *testing.T) {
	t.Parallel()

	tests := []struct {
		lang i18n.Lang
		args []string
		want string
	}{
		{lang: "en", args: []string{"ini", "import"}, want: "No php.ini has hand edits, so there is nothing to import\n"},
		{lang: "es", args: []string{"ini", "import", "--php", "8.5"}, want: "Ningún php.ini tiene ediciones a mano, así que no hay nada que importar\n"},
	}

	for _, tc := range tests {
		t.Run(string(tc.lang), func(t *testing.T) {
			t.Parallel()

			_, s := newTestService(t)
			applyOK(t, s, memoryLimit(), ApplyOptions{})

			got := runCommand(t, tc.lang, s, tc.args...)
			if got.code != 0 || got.stdout != tc.want || got.stderr != "" {
				t.Errorf("phpv %s = code %d, stdout %q, stderr %q, want code 0, stdout %q, no stderr", strings.Join(tc.args, " "), got.code, got.stdout, got.stderr, tc.want)
			}
		})
	}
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

	got := runCommand(t, "en", s, "ini", "import", "--json")

	var document map[string]any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("stdout %q is no JSON: %v", got.stdout, err)
	}

	if diff := cmp.Diff(map[string]any{"versions": []any{}}, document); diff != "" {
		t.Errorf("phpv ini import --json document with no php.ini (-want +got):\n%s", diff)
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
		"version": "8.5", "imported": []any{}, "left_out": []any{}, "backup": nil, "written": false,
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
	if !strings.Contains(got.stdout, "import") || !strings.Contains(got.stdout, "Move the hand edits of php.ini into the layer") {
		t.Errorf("phpv ini --help = %q, want the import command with its short text", got.stdout)
	}
}
