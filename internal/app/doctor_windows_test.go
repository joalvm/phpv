package app_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// doctorRelease is the version of the phpv that a doctor machine runs, a
// release, so the check of the launcher compares it.
const doctorRelease = "v0.2.0"

// generatedIni returns a php.ini as phpv writes it: the body, then the line
// that holds the SHA-256 of everything but that line.
func generatedIni(body string) string {
	sum := sha256.Sum256([]byte(body))

	return body + "; phpv-hash: " + hex.EncodeToString(sum[:]) + "\n"
}

// withFakePHP makes the php.exe of the version minor of the machine the fake
// PHP, which answers php --ini, and gives the version the php.ini that phpv
// wrote for it. It returns the folder of the version.
func withFakePHP(t *testing.T, m machine, minor string) string {
	t.Helper()

	dir := filepath.Join(m.root, "versions", minor)
	exe := filepath.Join(dir, "php.exe")

	if err := os.Remove(exe); err != nil {
		t.Fatal(err)
	}

	if err := os.Link(phpexectest.Build(t), exe); err != nil {
		t.Fatalf("link the fake PHP into %s: %v", dir, err)
	}

	if err := os.WriteFile(filepath.Join(dir, "php.ini"), []byte(generatedIni("memory_limit = 1G\n")), 0o600); err != nil {
		t.Fatal(err)
	}

	return dir
}

// doctorMachine returns a machine for phpv doctor, with the user
// environment of a user of its own and a count of the broadcasts. Its
// version 8.5 is active, runs the fake PHP, and has the php.ini that phpv
// wrote; its launcher is in the bin folder with the version file of its
// phpv, which is a release, and its Windows has the VC++ runtime 14.44. It
// has no program path, which turns off the refresh of the launcher that
// runs before every command but the doctor: a test of the doctor that must
// see the refresh sets one (see staleDoctor).
func doctorMachine(t *testing.T) (machine, *platformtest.UserEnvKey, *atomic.Int32) {
	t.Helper()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	m.activate(t, "8.5")
	m.phpvVersion = doctorRelease

	withFakePHP(t, m, "8.5")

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
// Composer before those of phpv, whose launcher is of an older phpv, whose
// Windows has a VC++ runtime older than the one PHP needs, whose PHPRC points
// PHP to the php.ini of the other PHP, and whose php.ini of phpv was edited
// by hand.
func troubledDoctor(t *testing.T) machine {
	t.Helper()

	m, _, _ := doctorMachine(t)
	m.windows = &vcWindows{installed: platform.LinkerVersion{Major: 14, Minor: 30}}

	edited := filepath.Join(m.root, "versions", "8.5", "php.ini")
	if err := os.WriteFile(edited, []byte("memory_limit = 9G\n"+generatedIni("memory_limit = 1G\n")), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(m.root, "bin", ".launcher-version"), []byte("v0.1.0"), 0o600); err != nil {
		t.Fatal(err)
	}

	xampp := filepath.Join(filepath.Dir(m.root), "xampp", "php")
	composerSetup := filepath.Join(filepath.Dir(m.root), "ProgramData", "ComposerSetup", "bin")

	writePHP(t, xampp, "7.4.33")

	if err := os.WriteFile(filepath.Join(xampp, "php.ini"), []byte("memory_limit = 2G\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(composerSetup, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(composerSetup, "composer.bat"), []byte("@echo off"), 0o700); err != nil {
		t.Fatal(err)
	}

	m.path = xampp + ";" + composerSetup + ";" + filepath.Join(m.root, "bin") + ";" + m.current()

	return m.withEnv("PHPRC", xampp)
}

// registryDoctor is a machine whose PHP reads the php.ini of a folder that
// the registry names, with no PHPRC set.
func registryDoctor(t *testing.T) machine {
	t.Helper()

	m := healthyDoctor(t)
	folder := filepath.Join(filepath.Dir(m.root), "registry php")

	if err := os.MkdirAll(folder, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(folder, "php.ini"), []byte("memory_limit = 2G\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	name, value, _ := strings.Cut(phpexectest.IniFilePath(folder), "=")

	return m.withEnv(name, value)
}

// scanningDoctor is a machine whose PHP parses two more .ini files, from the
// folder that PHP_INI_SCAN_DIR names.
func scanningDoctor(t *testing.T) machine {
	t.Helper()

	m := healthyDoctor(t)
	scan := filepath.Join(filepath.Dir(m.root), "scan")

	if err := os.MkdirAll(scan, 0o750); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"10-redis.ini", "20-xdebug.ini"} {
		if err := os.WriteFile(filepath.Join(scan, name), []byte("memory_limit = 2G\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return m.withEnv("PHP_INI_SCAN_DIR", scan)
}

// noIniDoctor is a machine whose active version has no php.ini, so PHP
// reads none.
func noIniDoctor(t *testing.T) machine {
	t.Helper()

	m := healthyDoctor(t)

	if err := os.Remove(filepath.Join(m.root, "versions", "8.5", "php.ini")); err != nil {
		t.Fatal(err)
	}

	return m
}

// notStartingDoctor is a machine whose PHP does not start, and says why.
func notStartingDoctor(t *testing.T) machine {
	t.Helper()

	m := healthyDoctor(t)
	phpexectest.Refuse(t, filepath.Join(m.root, "versions", "8.5"), 1, "The code execution cannot proceed because VCRUNTIME140.dll was not found")

	return m
}

// silentDoctor is a machine whose PHP does not start, and prints nothing:
// only its exit code says why.
func silentDoctor(t *testing.T) machine {
	t.Helper()

	m := healthyDoctor(t)
	phpexectest.Refuse(t, filepath.Join(m.root, "versions", "8.5"), 3221225781)

	return m
}

// withProject writes manifest as the composer.json of the working folder of
// the machine, and a DLL for each of dlls in the ext folder of its active
// version.
func withProject(t *testing.T, m machine, manifest string, dlls ...string) machine {
	t.Helper()

	if err := os.WriteFile(filepath.Join(m.project, "composer.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}

	ext := filepath.Join(m.root, "versions", "8.5", "ext")
	if err := os.MkdirAll(ext, 0o750); err != nil {
		t.Fatal(err)
	}

	for _, name := range dlls {
		platformtest.WritePE(t, filepath.Join(ext, "php_"+name+".dll"), platformtest.PE{Exports: []string{"get_module"}})
	}

	return m
}

// loadedProjectDoctor is a machine whose working folder is a project that
// asks for extensions that its PHP loads: one built in, and opcache, which
// PHP lists as Zend OPcache.
func loadedProjectDoctor(t *testing.T) machine {
	t.Helper()

	return withProject(t, healthyDoctor(t), `{"require": {"php": ">=8.2", "ext-json": "*", "ext-zend-opcache": "*"}}`)
}

// missingProjectDoctor is a machine whose working folder is a project that
// asks for an extension that its PHP loads, one that has its DLL and one
// that has none.
func missingProjectDoctor(t *testing.T) machine {
	t.Helper()

	return withProject(t, healthyDoctor(t), `{"require": {"ext-json": "*", "ext-mbstring": "*", "ext-redis": "*"}}`, "mbstring")
}

// invalidProjectDoctor is a machine whose working folder holds a composer.json
// that is no JSON.
func invalidProjectDoctor(t *testing.T) machine {
	t.Helper()

	return withProject(t, healthyDoctor(t), `{"require": `)
}

// staleDoctor is a machine whose launcher is of an older phpv than the one
// that runs, and whose program path is a file that would replace it: a
// command that refreshes the launcher before it runs leaves the launcher
// of this phpv in bin.
func staleDoctor(t *testing.T) machine {
	t.Helper()

	m := healthyDoctor(t)

	return m.runningFrom(staleLauncher(t, m, "v0.1.0"), doctorRelease)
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
		"healthy":             {machine: healthyDoctor, code: 0},
		"troubled":            {machine: troubledDoctor, code: 1},
		"empty":               {machine: emptyDoctor, code: 0},
		"fresh":               {machine: freshDoctor, code: 1},
		"no_runtime":          {machine: noRuntimeDoctor, code: 1},
		"registry":            {machine: registryDoctor, code: 1},
		"scanning":            {machine: scanningDoctor, code: 1},
		"no_ini":              {machine: noIniDoctor, code: 1},
		"not_starting":        {machine: notStartingDoctor, code: 1},
		"silent":              {machine: silentDoctor, code: 1},
		"php_pinned":          {machine: pinnedDoctor, code: 1},
		"project_ok":          {machine: loadedProjectDoctor, code: 0},
		"project_missing":     {machine: missingProjectDoctor, code: 1},
		"project_not_loading": {machine: notLoadingProjectDoctor, code: 1},
		"project_invalid":     {machine: invalidProjectDoctor, code: 1},
		"stale_launcher":      {machine: staleDoctor, code: 1},
		"home_open":           {machine: openHomeDoctor, code: 1},
	}
}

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

func TestDoctor_ChangesNothing(t *testing.T) {
	t.Parallel()

	m, key, broadcasts := doctorMachine(t)
	xampp := filepath.Join(filepath.Dir(m.root), "xampp", "php")
	writePHP(t, xampp, "7.4.33")

	// The launcher is stale and a program path is set, so a refresh before
	// the command would replace composer.exe and its version file.
	m = m.runningFrom(staleLauncher(t, m, "v0.1.0"), doctorRelease)
	m.path = xampp + ";" + m.current()
	withProject(t, m, `{"require": {"ext-redis": "*"}}`)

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
