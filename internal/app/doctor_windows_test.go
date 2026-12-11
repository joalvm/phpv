package app_test

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// doctorRelease is the version of the phpv that a doctor machine runs, a
// release, so the check of the launcher compares it.
const doctorRelease = "v0.2.0"

// doctorMachine returns a machine for phpv doctor, with the user
// environment of a user of its own and a count of the broadcasts. Its
// version 8.5 is active, its launcher is in the bin folder with the version
// file of its phpv, which is a release, and its Windows has the VC++ runtime
// 14.44. No program runs as launcher, so the launcher is never refreshed
// before the command, and what the machine holds is what the doctor reads.
func doctorMachine(t *testing.T) (machine, *platformtest.UserEnvKey, *atomic.Int32) {
	t.Helper()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	m.activate(t, "8.5")
	m.phpvVersion = doctorRelease

	if err := os.MkdirAll(filepath.Join(m.root, "bin"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(m.root, "bin", "composer.exe"), []byte("the launcher"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(m.root, "bin", ".launcher-version"), []byte(doctorRelease), 0o600); err != nil {
		t.Fatal(err)
	}

	key := platformtest.NewUserEnvKey(t)
	key.Set("Path", `C:\Windows;`+m.current())

	broadcasts := new(atomic.Int32)

	m.userEnvKey = key.Subkey
	m.broadcast = func() error {
		broadcasts.Add(1)

		return nil
	}

	return m, key, broadcasts
}

// healthyDoctor is a machine whose terminal runs the PHP and the Composer of
// phpv first.
func healthyDoctor(t *testing.T) machine {
	t.Helper()

	m, _, _ := doctorMachine(t)
	m.path = filepath.Join(m.root, "bin") + ";" + m.current()

	return m
}

// troubledDoctor is a machine whose terminal finds another PHP and another
// Composer before those of phpv, whose launcher is of an older phpv, and
// whose Windows has a VC++ runtime older than the one PHP needs.
func troubledDoctor(t *testing.T) machine {
	t.Helper()

	m, _, _ := doctorMachine(t)
	m.windows = &vcWindows{installed: platform.LinkerVersion{Major: 14, Minor: 30}}

	if err := os.WriteFile(filepath.Join(m.root, "bin", ".launcher-version"), []byte("v0.1.0"), 0o600); err != nil {
		t.Fatal(err)
	}

	xampp := filepath.Join(filepath.Dir(m.root), "xampp", "php")
	composerSetup := filepath.Join(filepath.Dir(m.root), "ProgramData", "ComposerSetup", "bin")

	writePHP(t, xampp, "7.4.33")

	if err := os.MkdirAll(composerSetup, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(composerSetup, "composer.bat"), []byte("@echo off"), 0o700); err != nil {
		t.Fatal(err)
	}

	m.path = xampp + ";" + composerSetup + ";" + filepath.Join(m.root, "bin") + ";" + m.current()

	return m
}

// doctorKind is a machine whose report the goldens hold, and the exit code
// of phpv doctor on it.
type doctorKind struct {
	machine func(*testing.T) machine
	code    int
}

// emptyDoctor is a machine with no version and no launcher, whose phpv is no
// release: every check is skipped.
func emptyDoctor(t *testing.T) machine {
	t.Helper()

	return newMachine(t, nil)
}

// freshDoctor is a machine with no version and no launcher, whose phpv is a
// release: its launcher is missing.
func freshDoctor(t *testing.T) machine {
	t.Helper()

	m := newMachine(t, nil)
	m.phpvVersion = doctorRelease

	return m
}

// noRuntimeDoctor is a machine with a version installed and a Windows that
// has no VC++ runtime.
func noRuntimeDoctor(t *testing.T) machine {
	t.Helper()

	m := healthyDoctor(t)
	m.windows = &vcWindows{}

	return m
}

func doctorKinds() map[string]doctorKind {
	return map[string]doctorKind{
		"healthy":    {machine: healthyDoctor, code: 0},
		"troubled":   {machine: troubledDoctor, code: 1},
		"empty":      {machine: emptyDoctor, code: 0},
		"fresh":      {machine: freshDoctor, code: 1},
		"no_runtime": {machine: noRuntimeDoctor, code: 1},
	}
}

func TestDoctor_PrintsItsReport(t *testing.T) {
	t.Parallel()

	for kind, tc := range doctorKinds() {
		for _, lang := range []string{"en", "es"} {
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

	for _, kind := range []string{"healthy", "troubled", "empty"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()

			m := doctorKinds()[kind].machine(t).colored()

			got := m.run("doctor")
			if got.stderr != "" {
				t.Fatalf("phpv doctor = %+v, want nothing on stderr", got)
			}

			assertGolden(t, m.withoutTemp(got.stdout))

			plain := m.run("doctor", "--no-color")
			if plain.stdout == got.stdout || plain.code != got.code {
				t.Errorf("phpv doctor --no-color = %+v, want the report without color and the same exit code %d", plain, got.code)
			}
		})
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

func TestDoctor_ChangesNothing(t *testing.T) {
	t.Parallel()

	m, key, broadcasts := doctorMachine(t)
	xampp := filepath.Join(filepath.Dir(m.root), "xampp", "php")
	writePHP(t, xampp, "7.4.33")

	m.path = xampp + ";" + m.current()

	files := func() map[string]string {
		found := map[string]string{}

		err := filepath.WalkDir(m.root, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}

			rel, _ := filepath.Rel(m.root, path)
			if entry.IsDir() || entry.Type()&os.ModeIrregular != 0 {
				found[rel] = "folder or junction"

				return nil
			}

			data, err := os.ReadFile(path)
			found[rel] = string(data)

			return err
		})
		if err != nil {
			t.Fatalf("read %s: %v", m.root, err)
		}

		return found
	}

	beforeFiles, beforeKey := files(), key.Snapshot()

	for _, args := range [][]string{{"doctor"}, {"doctor", "--json"}} {
		if got := m.run(args...); got.code != 1 {
			t.Fatalf("phpv %v = %+v, want exit 1", args, got)
		}
	}

	if diff := cmp.Diff(beforeFiles, files()); diff != "" {
		t.Errorf("the phpv folder after phpv doctor (-before +after):\n%s", diff)
	}

	if diff := cmp.Diff(beforeKey, key.Snapshot()); diff != "" || broadcasts.Load() != 0 {
		t.Errorf("after phpv doctor: %d broadcasts, want none; the user environment (-before +after):\n%s", broadcasts.Load(), diff)
	}
}
