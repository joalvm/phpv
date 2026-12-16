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

func TestCommands_SetupTellsEachStepThatHadSomethingToDo(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		lang i18n.Lang
		want string
	}{
		{
			name: "english",
			lang: i18n.English,
			want: "Added to the user PATH: %[1]s\\bin, %[1]s\\current.\n" +
				"Saved PHPV_HOME as %[1]s.\n" +
				"Copied phpv as the Composer launcher: %[1]s\\bin\\composer.exe.\n" +
				"%[2]s is another PHP, and it runs before the PHP of phpv. Run phpv doctor to see how to remove it.\n" +
				"Terminals that were open before keep the old PATH. Open a new terminal to use phpv.\n",
		},
		{
			name: "spanish",
			lang: "es",
			want: "Se agregó al PATH del usuario: %[1]s\\bin, %[1]s\\current.\n" +
				"PHPV_HOME se guardó como %[1]s.\n" +
				"Se copió phpv como lanzador de Composer: %[1]s\\bin\\composer.exe.\n" +
				"%[2]s es otro PHP, y se ejecuta antes que el PHP de phpv. Ejecuta phpv doctor para ver cómo quitarlo.\n" +
				"Las terminales que estaban abiertas antes siguen con el PATH anterior. Abre una terminal nueva para usar phpv.\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t, platformtest.NewUserEnvKey(t).Subkey)
			other := writeFiles(t, filepath.Join(t.TempDir(), "xampp"), "php.exe")
			f.env["PATH"] = filepath.Dir(other[0])

			got := runCommand(t, tc.lang, func() (*Service, error) { return f.service(), nil }, "setup")

			want := commandRun{stdout: fill(tc.want, f.home.Root(), other[0])}
			if diff := cmp.Diff(want, got, cmp.AllowUnexported(commandRun{})); diff != "" {
				t.Errorf("phpv setup (-want +got):\n%s", diff)
			}
		})
	}
}

// fill puts the phpv folder where text has %[1]s, and the path of the other
// PHP where it has %[2]s.
func fill(text, root, other string) string {
	return strings.NewReplacer("%[1]s", root, "%[2]s", other).Replace(text)
}

func TestCommands_SetupSaysThatAnotherRunHadNothingToDo(t *testing.T) {
	t.Parallel()

	f := newFixture(t, platformtest.NewUserEnvKey(t).Subkey)
	service := func() (*Service, error) { return f.service(), nil }

	if got := runCommand(t, i18n.English, service, "setup"); got.code != 0 {
		t.Fatalf("first phpv setup = %+v, want exit 0", got)
	}

	got := runCommand(t, i18n.English, service, "setup")

	want := commandRun{stdout: "The user PATH already has the phpv folders.\n" +
		"The Composer launcher is up to date: " + f.home.LauncherPath() + ".\n" +
		"Terminals that were open before keep the old PATH. Open a new terminal to use phpv.\n"}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(commandRun{})); diff != "" {
		t.Errorf("second phpv setup (-want +got):\n%s", diff)
	}
}

func TestCommands_SetupPrintsItsDocumentWithJSON(t *testing.T) {
	t.Parallel()

	f := newFixture(t, platformtest.NewUserEnvKey(t).Subkey)

	got := runCommand(t, i18n.English, func() (*Service, error) { return f.service(), nil }, "setup", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv setup --json = %+v, want exit 0 and nothing on stderr", got)
	}

	var document any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("decode %q: %v", got.stdout, err)
	}

	want := map[string]any{
		"path":      map[string]any{"added": []any{f.home.BinDir(), f.home.CurrentPath()}, "removed": []any{}},
		"phpv_home": map[string]any{"value": f.home.Root(), "saved": true},
		"launcher":  map[string]any{"path": f.home.LauncherPath(), "copied": true},
		"migration": nil,
		"other_php": []any{},
	}
	if diff := cmp.Diff(want, document); diff != "" {
		t.Errorf("phpv setup --json (-want +got):\n%s", diff)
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

func TestCommands_SetupTellsWhatItMigratedInEachLanguage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		lang i18n.Lang
		want string
	}{
		{
			name: "english",
			lang: i18n.English,
			want: "The php.ini of PHP 8.4 now comes from the layers of phpv. The old php.ini is saved as {root}\\versions\\8.4\\php.ini.phpv-bak.\n" +
				"The php.ini of PHP 8.5 now comes from the layers of phpv. The old php.ini is saved as {root}\\versions\\8.5\\php.ini.phpv-bak.\n" +
				"Moved to the global layer, for every version: gd, memory_limit.\n" +
				"Removed from the user PATH: {command}, %PHPV_HOME%\\composer.\n" +
				"Deleted the old Composer launchers: {root}\\composer\\composer.bat, {root}\\composer\\composer.\n" +
				"The old PowerShell phpv is still in {script}. phpv no longer uses it, and you can delete that folder.\n",
		},
		{
			name: "spanish",
			lang: "es",
			want: "El php.ini de PHP 8.4 ahora sale de las capas de phpv. El php.ini anterior se guardó como {root}\\versions\\8.4\\php.ini.phpv-bak.\n" +
				"El php.ini de PHP 8.5 ahora sale de las capas de phpv. El php.ini anterior se guardó como {root}\\versions\\8.5\\php.ini.phpv-bak.\n" +
				"Pasó a la capa global, para todas las versiones: gd, memory_limit.\n" +
				"Se quitó del PATH del usuario: {command}, %PHPV_HOME%\\composer.\n" +
				"Se borraron los lanzadores antiguos de Composer: {root}\\composer\\composer.bat, {root}\\composer\\composer.\n" +
				"El phpv de PowerShell sigue en {script}. phpv ya no lo usa, y puedes borrar esa carpeta.\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newPowerShellMachine(t)

			got := runCommand(t, tc.lang, func() (*Service, error) { return m.service(), nil }, "setup")

			// The lines of the migration come after the three steps before it
			// and before the closing line, which other tests check.
			lines := strings.SplitAfter(got.stdout, "\n")
			if got.code != 0 || got.stderr != "" || len(lines) < 10 {
				t.Fatalf("phpv setup = %+v, want exit 0 and a line for each step", got)
			}

			want := strings.NewReplacer("{root}", m.home.Root(), "{command}", m.command, "{script}", m.script).Replace(tc.want)
			if diff := cmp.Diff(want, strings.Join(lines[3:len(lines)-2], "")); diff != "" {
				t.Errorf("the lines of the migration of phpv setup (-want +got):\n%s", diff)
			}
		})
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
