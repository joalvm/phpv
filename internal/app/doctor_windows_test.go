package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

func TestDoctor_PrintsItsReport(t *testing.T) {
	t.Parallel()

	for kind, tc := range doctorKinds() {
		// Spanish is one scene, the one with the most to say: the goldens of
		// the English cover each case, and those of the doctor package the
		// words of each language.
		langs := []string{"en"}
		if kind == "troubled" {
			langs = append(langs, "es")
		}

		for _, lang := range langs {
			t.Run(lang+"_"+kind, func(t *testing.T) {
				t.Parallel()

				m := tc.machine(t).in(lang)

				got := m.run("doctor")
				if got.code != tc.code || got.stderr != "" {
					t.Fatalf("phpv doctor = exit %d, stderr %q, want exit %d and nothing on stderr", got.code, got.stderr, tc.code)
				}

				assertGolden(t, m.withoutTemp(got.stdout))
			})
		}
	}
}

func TestDoctor_PaintsItsStatusWordsWhenTheTerminalShowsColor(t *testing.T) {
	t.Parallel()

	m := doctorKinds()["troubled"].machine(t).colored()

	got := m.run("doctor")
	if got.stderr != "" {
		t.Fatalf("phpv doctor = %+v, want nothing on stderr", got)
	}

	assertGolden(t, m.withoutTemp(got.stdout))

	plain := m.run("doctor", "--no-color")
	if plain.stdout == got.stdout || plain.code != got.code {
		t.Errorf("phpv doctor --no-color = %+v, want the report without color and the same exit code %d", plain, got.code)
	}
}

func TestDoctor_PrintsItsDocumentInEnglishWhateverTheLanguage(t *testing.T) {
	t.Parallel()

	for kind, tc := range doctorKinds() {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()

			m := tc.machine(t)

			english := m.run("doctor", "--json")
			spanish := m.in("es").run("doctor", "--json")

			if english.code != tc.code || english.stderr != "" || spanish != english {
				t.Fatalf("phpv doctor --json = %+v in English and %+v in Spanish, want the same document, exit %d and nothing on stderr", english, spanish, tc.code)
			}

			assertGolden(t, m.withoutTemp(english.stdout))
		})
	}
}

func TestDoctor_WordsTheErrorOfACheckThatCannotRun(t *testing.T) {
	t.Parallel()

	// A current that is a real folder is not the link that phpv switches, so
	// no check can tell which version is active.
	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	writePHP(t, m.current(), "a PHP that phpv did not install")

	t.Run("text_es", func(t *testing.T) {
		t.Parallel()

		got := m.in("es").run("doctor")
		if got.code != 1 || got.stderr != "" {
			t.Fatalf("phpv doctor = %+v, want exit 1, the whole report and nothing on stderr", got)
		}

		assertGolden(t, m.withoutTemp(got.stdout))
	})

	t.Run("json_es", func(t *testing.T) {
		t.Parallel()

		got := m.in("es").run("doctor", "--json")
		if got.code != 1 || got.stderr != "" {
			t.Fatalf("phpv doctor --json = %+v, want exit 1, the whole document and nothing on stderr", got)
		}

		assertGolden(t, m.withoutTemp(got.stdout))
	})
}

func TestDoctor_AsksForANewTerminalWhenTheUserPathAlreadyHoldsCurrent(t *testing.T) {
	t.Parallel()

	m, key, _ := doctorMachine(t)
	m.path = `C:\Windows`

	// The subtests run one after the other: they share the user environment.
	for _, tc := range []struct {
		name string
		path string
	}{
		{name: "quoted", path: `C:\Windows;"` + m.current() + `";"` + filepath.Join(m.root, "bin") + `"`},
		{name: "missing", path: `C:\Windows`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key.Set("Path", tc.path)

			got := m.run("doctor")
			if got.code != 1 || got.stderr != "" {
				t.Fatalf("phpv doctor = %+v, want exit 1 and nothing on stderr", got)
			}

			assertGolden(t, m.withoutTemp(got.stdout))
		})
	}
}

// phpvFolder returns what the phpv folder root holds: the text of each file,
// and a marker for each folder or junction, by path below root. The log of
// the runs of PHP is the test's own file: it grows with each run, so the
// snapshot leaves it out.
func phpvFolder(t *testing.T, root string) map[string]string {
	t.Helper()

	found := map[string]string{}

	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, _ := filepath.Rel(root, path)
		if entry.Name() == phpexectest.RunLog {
			return nil
		}

		if entry.IsDir() || entry.Type()&os.ModeIrregular != 0 {
			found[rel] = "folder or junction"

			return nil
		}

		data, err := os.ReadFile(path)
		found[rel] = string(data)

		return err
	})
	if err != nil {
		t.Fatalf("read %s: %v", root, err)
	}

	return found
}

// doctorSpellings returns the ways to write phpv doctor: with flags before
// it and after it, and with a flag that takes a value, which a command
// that reads only must not mistake for another command.
func doctorSpellings() [][]string {
	return [][]string{
		{"doctor"},
		{"doctor", "--json"},
		{"--no-color", "doctor"},
		{"--verbose", "--json", "doctor", "--no-color"},
		{"--yes=false", "doctor"},
	}
}

func TestDoctor_NoSpellingOfItRefreshesTheLauncher(t *testing.T) {
	t.Parallel()

	for _, args := range doctorSpellings() {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			t.Parallel()

			m := staleDoctor(t)

			if got := m.run(args...); got.code != 1 {
				t.Fatalf("phpv %v = %+v, want exit 1, the problem of the launcher", args, got)
			}

			assertLauncherState(t, m, "old launcher", "v0.1.0")
		})
	}
}

func TestDoctor_NoSpellingOfItDeletesTheOldPhpvThatAnyOtherCommandDeletes(t *testing.T) {
	t.Parallel()

	for _, args := range doctorSpellings() {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			t.Parallel()

			m := staleDoctor(t)
			old := m.executable + ".old"

			if err := os.WriteFile(old, []byte(oldPhpv), 0o700); err != nil {
				t.Fatal(err)
			}

			if got := m.run(args...); got.code != 1 {
				t.Fatalf("phpv %v = %+v, want exit 1, the problem of the launcher", args, got)
			}

			if data, err := os.ReadFile(old); err != nil || string(data) != oldPhpv {
				t.Errorf("phpv.exe.old after phpv %v = %q, %v, want it kept: the doctor changes nothing", args, data, err)
			}

			// The same file goes with any other command, so the doctor keeps
			// it because it reads only, and not because nothing deletes it.
			m.run("list")

			if _, err := os.Stat(old); !os.IsNotExist(err) {
				t.Errorf("stat phpv.exe.old after phpv list = %v, want the file deleted", err)
			}
		})
	}
}

func TestDoctor_SaysTheSameInEveryFolder(t *testing.T) {
	t.Parallel()

	m := healthyDoctor(t)
	text, document := m.run("doctor"), m.run("doctor", "--json")

	// A project that asks for an extension that PHP lacks, a composer.json
	// that is no JSON, and one that is a folder, which cannot be read.
	manifests := map[string]func(path string) error{
		"a_project":             func(path string) error { return os.WriteFile(path, []byte(`{"require": {"ext-redis": "*"}}`), 0o600) },
		"a_broken_project":      func(path string) error { return os.WriteFile(path, []byte(`{"require": `), 0o600) },
		"an_unreadable_project": func(path string) error { return os.Mkdir(path, 0o750) },
	}

	for name, write := range manifests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			there := m
			there.project = t.TempDir()

			if err := write(filepath.Join(there.project, "composer.json")); err != nil {
				t.Fatal(err)
			}

			assertOutput(t, []string{"doctor"}, there.run("doctor"), text)
			assertOutput(t, []string{"doctor", "--json"}, there.run("doctor", "--json"), document)
		})
	}
}

func TestDoctor_TheStepForAMissingPhpIniWritesIt(t *testing.T) {
	t.Parallel()

	m := noIniDoctor(t)

	// A real PHP has an ext folder, which writing its php.ini lists.
	if err := os.MkdirAll(filepath.Join(m.root, "versions", "8.5", "ext"), 0o750); err != nil {
		t.Fatal(err)
	}

	read := func(code int) (status, hint string) {
		got := m.run("doctor", "--json")

		var document struct {
			Checks []struct{ ID, Status, Hint string } `json:"checks"`
		}

		if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || got.code != code {
			t.Fatalf("phpv doctor --json = %+v, %v, want exit %d and a document", got, err, code)
		}

		for _, check := range document.Checks {
			if check.ID == "php_ini_read" {
				return check.Status, check.Hint
			}
		}

		t.Fatalf("phpv doctor --json = %q, want a check php_ini_read", got.stdout)

		return "", ""
	}

	if status, hint := read(1); status != "problem" || !strings.Contains(hint, "phpv ini import") {
		t.Fatalf("php_ini_read with no php.ini = %q with the hint %q, want a problem that names phpv ini import", status, hint)
	}

	if got := m.run("ini", "import"); got.code != 0 {
		t.Fatalf("phpv ini import = %+v, want exit 0", got)
	}

	if status, hint := read(0); status != "ok" {
		t.Errorf("php_ini_read after phpv ini import = %q with the hint %q, want ok", status, hint)
	}
}

func TestDoctor_ChangesNothing(t *testing.T) {
	t.Parallel()

	m, key, broadcasts := doctorMachine(t)
	xampp := filepath.Join(filepath.Dir(m.root), "xampp", "php")
	writePHP(t, xampp, "7.4.33")

	// The launcher is stale and a program path is set, so a refresh before
	// the command would replace composer.exe and its version file.
	m = m.runningFrom(staleLauncher(t, m, "v0.1.0"), doctorRelease)
	m.path = xampp + ";" + m.current()

	runs := phpexectest.WatchRuns(t, filepath.Join(m.root, "versions", "8.5"))

	files := func() map[string]string { return phpvFolder(t, m.root) }

	beforeFiles, beforeKey := files(), key.Snapshot()

	for _, args := range [][]string{{"doctor"}, {"doctor", "--json"}} {
		if got := m.run(args...); got.code != 1 {
			t.Fatalf("phpv %v = %+v, want exit 1", args, got)
		}
	}

	if diff := cmp.Diff(beforeFiles, files()); diff != "" {
		t.Errorf("the phpv folder after phpv doctor (-before +after):\n%s", diff)
	}

	// PHP starts once for each run of the doctor, with no -n and no -c, and
	// only the flags that make it print its startup lines and keep the
	// functions of the report: it reports the files it reads and the modules
	// it loads, writes nothing, and checks nothing else.
	const start = "-d display_startup_errors=1 -d display_errors=stderr -d error_reporting=-1 -d log_errors=0 -d disable_functions= -r "

	if got := runs(); len(got) != 2 || !strings.HasPrefix(got[0], start) || !strings.HasPrefix(got[1], start) {
		t.Errorf("the runs of PHP by phpv doctor, twice = %q, want one start each, with only the flags %q", got, start)
	}

	if diff := cmp.Diff(beforeKey, key.Snapshot()); diff != "" || broadcasts.Load() != 0 {
		t.Errorf("after phpv doctor: %d broadcasts, want none; the user environment (-before +after):\n%s", broadcasts.Load(), diff)
	}
}
