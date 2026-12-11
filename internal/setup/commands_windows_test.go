package setup

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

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
			want: "phpv: could not read or write PHPV_HOME in the user environment. " +
				"Check that no policy or program blocks the registry of your user, then run phpv setup again.\n",
		},
		{
			name: "spanish",
			lang: "es",
			want: "phpv: no se pudo leer o escribir PHPV_HOME en el entorno del usuario. " +
				"Comprueba que ninguna política ni programa bloquee el registro de tu usuario y ejecuta phpv setup de nuevo.\n",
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
	if want := "phpv: could not announce the change of the user environment: a window did not answer\n"; got.code != 0 || got.stderr != want {
		t.Errorf("phpv setup --verbose = exit %d, stderr %q, want exit 0 and %q", got.code, got.stderr, want)
	}
}
