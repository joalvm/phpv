package setup

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestCommands_SetupTellsEachStepThatHadSomethingToDoAndAnotherPHP(t *testing.T) {
	t.Parallel()

	f := newFixture(t, platformtest.NewUserEnvKey(t).Subkey)
	f.installComposer(t)

	other := writeFiles(t, filepath.Join(t.TempDir(), "xampp"), "php.exe")
	f.env["PATH"] = filepath.Dir(other[0])

	got := runCommand(t, i18n.English, func() (*Service, error) { return f.service(), nil }, "setup")

	text := consoletest.Collapsed(got.stdout)
	for _, want := range []string{
		"INFO Making this machine ready.",
		"User PATH bin, current and Composer's globals at the front DONE",
		"PHPV_HOME " + f.home.Root() + " DONE",
		"Composer launcher DONE",
		"WARNING " + other[0] + " is another PHP, and it runs before the PHP of phpv.",
		"→ See how to remove it with phpv doctor",
		"DONE Open a new terminal to use phpv.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("phpv setup prints %q, want it to hold %q", text, want)
		}
	}

	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv setup = %+v, want exit 0 and nothing on stderr", got)
	}
}

func TestCommands_SetupSaysThatAnotherRunHadNothingToDo(t *testing.T) {
	t.Parallel()

	f := newFixture(t, platformtest.NewUserEnvKey(t).Subkey)
	f.installComposer(t)

	service := func() (*Service, error) { return f.service(), nil }

	if got := runCommand(t, i18n.English, service, "setup"); got.code != 0 {
		t.Fatalf("first phpv setup = %+v, want exit 0", got)
	}

	got := runCommand(t, i18n.English, service, "setup")

	want := "INFO Making this machine ready. User PATH bin, current and Composer's globals at the front ALREADY SO " +
		"Composer launcher ALREADY SO DONE This machine is ready."
	if text := consoletest.Collapsed(got.stdout); got.code != 0 || got.stderr != "" || text != want {
		t.Errorf("second phpv setup = %+v, prints %q, want exit 0 and %q", got, text, want)
	}
}

func TestCommands_SetupPrintsItsDocumentWithJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		composer bool
		launcher map[string]any
	}{
		{
			name: "with_composer", composer: true,
			launcher: map[string]any{"path": "", "copied": true, "skipped": false},
		},
		{
			name:     "without_composer",
			launcher: map[string]any{"path": "", "copied": false, "skipped": true},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t, platformtest.NewUserEnvKey(t).Subkey)
			if tc.composer {
				f.installComposer(t)
			}

			got := runCommand(t, i18n.English, func() (*Service, error) { return f.service(), nil }, "setup", "--json")
			if got.code != 0 || got.stderr != "" {
				t.Fatalf("phpv setup --json = %+v, want exit 0 and nothing on stderr", got)
			}

			var document any
			if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
				t.Fatalf("decode %q: %v", got.stdout, err)
			}

			tc.launcher["path"] = f.home.LauncherPath()

			want := map[string]any{
				"path":      map[string]any{"added": []any{f.home.BinDir(), f.home.CurrentPath(), f.home.ComposerBinDir()}, "removed": []any{}},
				"phpv_home": map[string]any{"value": f.home.Root(), "saved": true},
				"launcher":  tc.launcher,
				"migration": nil,
				"other_php": []any{},
			}
			if diff := cmp.Diff(want, document); diff != "" {
				t.Errorf("phpv setup --json (-want +got):\n%s", diff)
			}
		})
	}
}

func TestCommands_SetupPrintsNoLineOfTheLauncherWithoutComposer(t *testing.T) {
	t.Parallel()

	f := newFixture(t, platformtest.NewUserEnvKey(t).Subkey)
	service := func() (*Service, error) { return f.service(), nil }

	got := runCommand(t, i18n.English, service, "setup")

	want := "INFO Making this machine ready. User PATH bin, current and Composer's globals at the front DONE " +
		"PHPV_HOME " + f.home.Root() + " DONE DONE Open a new terminal to use phpv."
	if text := consoletest.Collapsed(got.stdout); got.code != 0 || got.stderr != "" || text != want {
		t.Errorf("phpv setup without composer.phar = %+v, prints %q, want exit 0 and %q", got, text, want)
	}
}

func TestCommands_SetupNamesTheValueOfTheUserEnvironmentThatFailed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		lang i18n.Lang
		want string
	}{
		{
			name: "english",
			lang: i18n.English,
			want: consoletest.ErrorBlock("Could not read or write PHPV_HOME in the user environment", "Check that no policy or program blocks the registry of your user, then run phpv setup again"),
		},
		{
			name: "spanish",
			lang: "es",
			want: consoletest.ErrorBlock("No se pudo leer o escribir PHPV_HOME en el entorno del usuario", "Comprueba que ninguna política ni programa bloquee el registro de tu usuario y ejecuta phpv setup de nuevo"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			key := platformtest.NewUserEnvKey(t)
			key.SetBinary("PHPV_HOME", []byte{1, 2, 3})
			f := newFixture(t, key.Subkey)

			got := runCommand(t, tc.lang, func() (*Service, error) { return f.service(), nil }, "setup")

			want := commandRun{stderr: tc.want, code: 1}
			if diff := cmp.Diff(want, got, cmp.AllowUnexported(commandRun{})); diff != "" {
				t.Errorf("phpv setup (-want +got):\n%s", diff)
			}
		})
	}
}

func TestCommands_SetupShowsAFailedBroadcastOnlyWithVerbose(t *testing.T) {
	t.Parallel()

	f := newFixture(t, platformtest.NewUserEnvKey(t).Subkey)
	f.options.Broadcast = func() error { return errors.New("a window did not answer") }
	service := func() (*Service, error) { return f.service(), nil }

	got := runCommand(t, i18n.English, service, "setup", "--verbose")
	if want := consoletest.Detail("could not announce the change of the user environment: a window did not answer"); got.code != 0 || got.stderr != want {
		t.Errorf("phpv setup --verbose = exit %d, stderr %q, want exit 0 and %q", got.code, got.stderr, want)
	}
}

func TestCommands_SetupTellsWhatItMigrated(t *testing.T) {
	t.Parallel()

	m := newPowerShellMachine(t)

	got := runCommand(t, i18n.English, func() (*Service, error) { return m.service(), nil }, "setup")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv setup = %+v, want exit 0 and nothing on stderr", got)
	}

	text := consoletest.Collapsed(got.stdout)
	for _, want := range []string{
		"The php.ini of PHP 8.4 now comes from the layers of phpv. The old php.ini is saved as " + filepath.Join(m.home.Root(), "versions", "8.4", "php.ini.phpv-bak") + ".",
		"The php.ini of PHP 8.5 now comes from the layers of phpv.",
		"Moved to the global layer, for every version: gd, memory_limit.",
		"Removed from the user PATH: " + m.command + ", %PHPV_HOME%\\composer.",
		"Deleted the old Composer launchers: " + filepath.Join(m.home.Root(), "composer", "composer.bat") + ", " + filepath.Join(m.home.Root(), "composer", "composer") + ".",
		"The old PowerShell phpv is still in " + m.script + ". phpv no longer uses it, and you can delete that folder.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("phpv setup prints %q, want it to hold %q", text, want)
		}
	}
}

func TestCommands_SetupPrintsTheMigrationInItsDocument(t *testing.T) {
	t.Parallel()

	m := newPowerShellMachine(t)

	got := runCommand(t, i18n.English, func() (*Service, error) { return m.service(), nil }, "setup", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv setup --json = %+v, want exit 0 and nothing on stderr", got)
	}

	var document struct {
		Migration map[string]json.RawMessage `json:"migration"`
	}

	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("decode %q: %v", got.stdout, err)
	}

	keys := make([]string, 0, len(document.Migration))
	for key := range document.Migration {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	if want := []string{"deleted", "global", "old_files", "old_script", "versions"}; cmp.Diff(want, keys) != "" {
		t.Errorf("phpv setup --json migration holds the keys %q, want %q", keys, want)
	}

	if script, _ := json.Marshal(m.script); string(document.Migration["old_script"]) != string(script) {
		t.Errorf("phpv setup --json old_script = %s, want %s", document.Migration["old_script"], script)
	}
}
