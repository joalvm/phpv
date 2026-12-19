package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// setupMachine returns a machine ready for phpv setup: the binary of phpv
// that runs, a user environment of its own whose PATH is that of a user, and
// a count of the broadcasts. The PATH of the process holds a folder with
// another PHP, which lies beside the phpv folder, and the phpv folder holds
// composer.phar, so setup copies the launcher. It returns the user
// environment and the count too.
func setupMachine(t *testing.T) (machine, *platformtest.UserEnvKey, *atomic.Int32) {
	t.Helper()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	m.activate(t, "8.5")
	writePhar(t, m)

	binary := filepath.Join(t.TempDir(), "phpv.exe")
	if err := os.WriteFile(binary, []byte("the phpv binary that runs"), 0o700); err != nil {
		t.Fatal(err)
	}

	other := filepath.Join(filepath.Dir(m.root), "xampp", "php")
	if err := os.MkdirAll(other, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(other, "php.exe"), []byte("another php"), 0o700); err != nil {
		t.Fatal(err)
	}

	key := platformtest.NewUserEnvKey(t)
	key.Set("Path", `C:\Windows;%USERPROFILE%\bin`)

	broadcasts := new(atomic.Int32)

	m = m.runningFrom(binary, "v0.1.0")
	m.path = other + ";" + filepath.Join(m.current())
	m.userEnvKey = key.Subkey
	m.broadcast = func() error {
		broadcasts.Add(1)

		return nil
	}

	return m, key, broadcasts
}

// withoutTemp returns text as withoutRoot does, and with the folder that
// holds the phpv folder replaced by <tmp>.
func (m machine) withoutTemp(text string) string {
	parent := strings.ReplaceAll(filepath.Dir(m.root), `\`, "/")

	return strings.ReplaceAll(m.withoutRoot(text), parent, "<tmp>")
}

func TestSetup_PrintsWhatItDid(t *testing.T) {
	t.Parallel()

	tests := map[string][]string{
		"en": {
			"INFO Making this machine ready.", "User PATH bin, current and Composer's globals at the front DONE", "PHPV_HOME", "Composer launcher DONE",
			"WARNING <tmp>/xampp/php/php.exe is another PHP, and it runs before the PHP of phpv.", "→ See how to remove it with phpv doctor",
			"DONE Open a new terminal to use phpv.",
		},
		"es": {
			"INFO Preparando esta máquina.", "PATH del usuario bin, current y globales de Composer al frente LISTO", "PHPV_HOME", "Lanzador de Composer", "LISTO",
			"AVISO <tmp>/xampp/php/php.exe es otro PHP, y se ejecuta antes que el PHP de phpv.", "→ Mira cómo quitarlo con phpv doctor",
			"LISTO Abre una terminal nueva para usar phpv.",
		},
	}

	for lang, lines := range tests {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()

			m, _, _ := setupMachine(t)
			m = m.in(lang)

			got := m.run("setup")
			got.stdout = m.withoutTemp(got.stdout)

			assertShowsWithStderr(t, []string{"setup"}, got, run{}, lines...)
		})
	}
}

func TestSetup_ASecondRunSaysThatNothingChanged(t *testing.T) {
	t.Parallel()

	tests := map[string][]string{
		"en": {"User PATH bin, current and Composer's globals at the front ALREADY SO", "Composer launcher ALREADY SO", "WARNING <tmp>/xampp/php/php.exe", "DONE This machine is ready."},
		"es": {"PATH del usuario bin, current y globales de Composer al frente YA ESTABA", "Lanzador de Composer YA ESTABA", "AVISO <tmp>/xampp/php/php.exe", "LISTO Esta máquina está lista."},
	}

	for lang, lines := range tests {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()

			m, key, broadcasts := setupMachine(t)
			m = m.in(lang)
			m.succeed(t, "setup")

			before := key.Snapshot()

			got := m.run("setup")
			got.stdout = m.withoutTemp(got.stdout)

			assertShowsWithStderr(t, []string{"setup"}, got, run{}, lines...)

			if diff := cmp.Diff(before, key.Snapshot()); diff != "" || broadcasts.Load() != 1 {
				t.Errorf("second phpv setup: %d broadcasts, want one for the first run alone; the user environment (-first +second):\n%s", broadcasts.Load(), diff)
			}
		})
	}
}

func TestSetup_PrintsItsDocument(t *testing.T) {
	t.Parallel()

	m, _, _ := setupMachine(t)

	first := m.run("setup", "--json")
	if first.code != 0 || first.stderr != "" {
		t.Fatalf("phpv setup --json = exit %d, stderr %q, want exit 0 and nothing on stderr", first.code, first.stderr)
	}

	second := m.run("setup", "--json")
	if second.code != 0 || second.stderr != "" {
		t.Fatalf("second phpv setup --json = exit %d, stderr %q, want exit 0 and nothing on stderr", second.code, second.stderr)
	}

	assertGolden(t, m.withoutTemp(first.stdout)+m.withoutTemp(second.stdout))
}

func TestSetup_VerboseShowsABroadcastThatFailsAndGoesOn(t *testing.T) {
	t.Parallel()

	m, _, _ := setupMachine(t)
	m.broadcast = func() error { return errors.New("a window did not answer") }

	got := m.run("setup", "--verbose")
	if got.code != 0 || got.stderr != consoletest.Detail("could not announce the change of the user environment: a window did not answer") {
		t.Errorf("phpv setup --verbose with a broadcast that fails = exit %d, stderr %q, want exit 0 and the line on stderr", got.code, got.stderr)
	}

	quiet := m.run("setup")
	if quiet.code != 0 || quiet.stderr != "" {
		t.Errorf("phpv setup with a broadcast that fails = exit %d, stderr %q, want exit 0 and nothing on stderr", quiet.code, quiet.stderr)
	}
}

func TestSetup_ExitsWithItsCodes(t *testing.T) {
	t.Parallel()

	missing := func(t *testing.T) machine {
		t.Helper()

		m, _, _ := setupMachine(t)
		m.userEnvKey += "-missing"

		return m
	}

	tests := []struct {
		name    string
		machine func(*testing.T) machine
		args    []string
		code    int
		english string
		spanish string
	}{
		{
			name:    "user_environment_that_cannot_be_read",
			machine: missing,
			args:    []string{"setup"},
			code:    1,
			english: consoletest.ErrorBlock("Could not read or write PATH in the user environment", "Check that no policy or program blocks the registry of your user, then run phpv setup again"),
			spanish: consoletest.ErrorBlock("No se pudo leer o escribir PATH en el entorno del usuario", "Comprueba que ninguna política ni programa bloquee el registro de tu usuario y ejecuta phpv setup de nuevo"),
		},
		{
			name: "no_user_environment_key",
			machine: func(t *testing.T) machine {
				t.Helper()

				m, _, _ := setupMachine(t)
				m.userEnvKey = ""

				return m
			},
			args:    []string{"setup"},
			code:    1,
			english: consoletest.ErrorBlock("Something went wrong that phpv did not expect", "Run the command again with --verbose, and report what it prints as an issue of phpv on GitHub"),
			spanish: consoletest.ErrorBlock("Algo salió mal y phpv no lo esperaba", "Vuelve a ejecutar el comando con --verbose y reporta lo que muestre como un issue de phpv en GitHub"),
		},
		{
			name: "bad_usage",
			machine: func(t *testing.T) machine {
				t.Helper()

				m, _, _ := setupMachine(t)

				return m
			},
			args:    []string{"setup", "now"},
			code:    2,
			english: "",
			spanish: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			english := tc.machine(t).run(tc.args...)
			spanish := tc.machine(t).in("es").run(tc.args...)

			if english.code != tc.code || spanish.code != tc.code || english.stdout != "" || spanish.stdout != "" {
				t.Fatalf("phpv %v = %+v in English and %+v in Spanish, want exit %d and nothing on stdout", tc.args, english, spanish, tc.code)
			}

			if tc.english != "" && (english.stderr != tc.english || spanish.stderr != tc.spanish) {
				t.Errorf("phpv %v stderr = %q in English and %q in Spanish, want %q and %q", tc.args, english.stderr, spanish.stderr, tc.english, tc.spanish)
			}
		})
	}
}

func TestSetup_AComposerInUseStopsItWithItsCode(t *testing.T) {
	t.Parallel()

	m, key, broadcasts := setupMachine(t)

	bin := filepath.Join(m.root, "bin")
	if err := os.MkdirAll(bin, 0o750); err != nil {
		t.Fatal(err)
	}

	launcher := filepath.Join(bin, "composer.exe")
	if err := os.WriteFile(launcher, []byte("an older launcher"), 0o700); err != nil {
		t.Fatal(err)
	}

	// Windows keeps the file in use for as long as a rename retries, so the
	// test runs phpv once, with the document, which holds the code and the
	// text.
	platformtest.HoldOpen(t, launcher)
	got := m.run("setup", "--json")

	if got.code != 1 || got.stderr != "" || !strings.Contains(got.stdout, `"code": "launcher_in_use"`) ||
		!strings.Contains(got.stdout, "because Composer is running") {
		t.Errorf("phpv setup --json with composer.exe in use = %+v, want exit 1 and the error launcher_in_use", got)
	}

	// The steps before the launcher stay done and are announced.
	if path, _ := key.Value("Path"); !strings.HasPrefix(path, filepath.Join(m.root, "bin")+";") || broadcasts.Load() != 1 {
		t.Errorf("after a phpv setup that stopped at the launcher, the user PATH is %q with %d broadcasts, want the folders of phpv in it and one broadcast", path, broadcasts.Load())
	}
}
