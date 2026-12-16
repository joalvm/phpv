package app_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/selfupdate/selfupdatetest"
)

const oldPhpv = "the old phpv"

// newPhpv returns the phpv.exe that the zip of a release holds in these
// tests: a program of this machine, which the update checks before it puts
// the file in place.
func newPhpv(t *testing.T) string {
	t.Helper()

	return selfupdatetest.PhpvExe(t, runtime.GOARCH, "the new phpv")
}

// noUninstallEntries is a registry key that no test creates, so the
// machine of a test lists no program that WinGet installed.
const noUninstallEntries = `Software\phpv-test-no-uninstall-entries`

// releaseMachine returns a machine whose running program is a phpv.exe of
// version current, in a folder of its own, beside a fake page of releases
// whose latest release is latest. Both architectures have a zip.
func releaseMachine(t *testing.T, current, latest string) (machine, *selfupdatetest.Server, string) {
	t.Helper()

	zip := selfupdatetest.PhpvZip(t, newPhpv(t))

	return releaseMachineOf(t, current, selfupdatetest.Release{
		Version: latest,
		Zips:    map[string][]byte{"amd64": zip, "arm64": zip},
	})
}

// releaseMachineOf returns a machine as releaseMachine does, whose latest
// release is release.
func releaseMachineOf(t *testing.T, current string, release selfupdatetest.Release) (machine, *selfupdatetest.Server, string) {
	t.Helper()

	server := selfupdatetest.NewServer(t, release)

	exe := filepath.Join(t.TempDir(), "phpv.exe")
	if err := os.WriteFile(exe, []byte(oldPhpv), 0o700); err != nil {
		t.Fatal(err)
	}

	m := newMachine(t, nil).runningFrom(exe, current)
	m.releasesURL = server.URL

	return m, server, exe
}

// scoopMachine returns a machine whose running program sits where Scoop
// puts phpv, below apps\phpv, beside a shims folder, and the server that
// must never be asked.
func scoopMachine(t *testing.T) (machine, *selfupdatetest.Server) {
	t.Helper()

	m, server, _ := releaseMachine(t, "v0.1.0", "v0.1.1")

	current := filepath.Join(t.TempDir(), "scoop", "apps", "phpv", "current")
	for _, dir := range []string{current, filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(current))), "shims")} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	exe := filepath.Join(current, "phpv.exe")
	if err := os.WriteFile(exe, []byte(oldPhpv), 0o700); err != nil {
		t.Fatal(err)
	}

	return m.runningFrom(exe, "v0.1.0"), server
}

// withLauncher writes the launcher of Composer that the phpv of version
// copied into the phpv folder of m, a file that the phpv that runs can tell
// from its own, and returns the path of composer.exe.
func withLauncher(t *testing.T, m machine, version string) string {
	t.Helper()

	bin := filepath.Join(m.root, "bin")
	if err := os.MkdirAll(bin, 0o750); err != nil {
		t.Fatal(err)
	}

	launcher := filepath.Join(bin, "composer.exe")

	for path, content := range map[string]string{launcher: "the old launcher", filepath.Join(bin, ".launcher-version"): version} {
		if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	return launcher
}

// selfUpdateScenario is a machine where phpv self-update does something, and
// the lines that it prints in each language, read with collapsed.
type selfUpdateScenario struct {
	machine func(t *testing.T) machine
	english []string
	spanish []string
}

// lines returns what phpv self-update prints in lang.
func (sc selfUpdateScenario) lines(lang string) []string {
	if lang == "es" {
		return sc.spanish
	}

	return sc.english
}

// selfUpdateScenarios returns the scenarios of TestSelfUpdate_PrintsWhatItDid
// by name.
func selfUpdateScenarios() map[string]selfUpdateScenario {
	return map[string]selfUpdateScenario{
		"updated": {
			machine: func(t *testing.T) machine {
				t.Helper()

				m, _, _ := releaseMachine(t, "v0.1.0", "v0.1.1")

				return m
			},
			english: []string{"Download phpv v0.1.1", "DONE phpv updated from v0.1.0 to v0.1.1."},
			spanish: []string{"Descargar phpv v0.1.1", "LISTO phpv se actualizó de v0.1.0 a v0.1.1."},
		},
		"updated_with_a_launcher": {
			machine: func(t *testing.T) machine {
				t.Helper()

				m, _, _ := releaseMachine(t, "v0.1.0", "v0.1.1")
				withLauncher(t, m, "v0.1.0")

				return m
			},
			english: []string{"Download phpv v0.1.1", "DONE phpv updated from v0.1.0 to v0.1.1."},
			spanish: []string{"Descargar phpv v0.1.1", "LISTO phpv se actualizó de v0.1.0 a v0.1.1."},
		},
		"newest": {
			machine: func(t *testing.T) machine {
				t.Helper()

				m, _, _ := releaseMachine(t, "v0.1.1", "v0.1.1")

				return m
			},
			english: []string{"DONE phpv v0.1.1 is the newest release."},
			spanish: []string{"LISTO phpv v0.1.1 es la versión más reciente."},
		},
		"scoop": {
			machine: func(t *testing.T) machine {
				t.Helper()

				m, _ := scoopMachine(t)

				return m
			},
			english: []string{"INFO phpv was installed with Scoop.", "→ Update it with scoop update phpv"},
			spanish: []string{"INFO phpv se instaló con Scoop.", "→ Actualízalo con scoop update phpv"},
		},
	}
}

func TestSelfUpdate_PrintsWhatItDid(t *testing.T) {
	t.Parallel()

	for name, scenario := range selfUpdateScenarios() {
		for _, lang := range []string{"en", "es"} {
			t.Run(name+"/"+lang, func(t *testing.T) {
				t.Parallel()

				t.Run("text", func(t *testing.T) {
					t.Parallel()

					got := scenario.machine(t).in(lang).run("self-update")
					assertShowsWithStderr(t, []string{"self-update"}, got, run{}, scenario.lines(lang)...)
				})

				t.Run("json", func(t *testing.T) {
					t.Parallel()

					got := scenario.machine(t).in(lang).run("self-update", "--json")
					if got.code != 0 || got.stderr != "" {
						t.Errorf("phpv self-update --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
					}

					assertGolden(t, got.stdout)
				})
			})
		}
	}
}

func TestSelfUpdate_AnUpdateReplacesThePhpvThatRuns(t *testing.T) {
	t.Parallel()

	m, _, exe := releaseMachine(t, "v0.1.0", "v0.1.1")

	assertShows(t, []string{"self-update"}, m.run("self-update"), 0, "DONE phpv updated from v0.1.0 to v0.1.1.")

	for path, want := range map[string]string{exe: newPhpv(t), exe + ".old": oldPhpv} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("%s holds %q, %v, want %q", path, got, err, want)
		}
	}
}

func TestSelfUpdate_AnUpdateCopiesTheNewPhpvAsTheLauncher(t *testing.T) {
	t.Parallel()

	m, _, _ := releaseMachine(t, "v0.1.0", "v0.1.1")
	launcher := withLauncher(t, m, "v0.1.0")

	assertShows(t, []string{"self-update"}, m.run("self-update"), 0, "DONE phpv updated from v0.1.0 to v0.1.1.")
	assertLauncherState(t, m, newPhpv(t), "v0.1.1")

	if _, err := os.Stat(launcher + ".old"); !os.IsNotExist(err) {
		t.Errorf("stat of %s.old = %v, want none: the launcher is replaced, not set aside", launcher, err)
	}
}

func TestSelfUpdate_AScoopInstallMakesNoRequest(t *testing.T) {
	t.Parallel()

	m, server := scoopMachine(t)

	assertShows(t, []string{"self-update"}, m.run("self-update"), 0, "INFO phpv was installed with Scoop.", "→ Update it with scoop update phpv")

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("phpv self-update on a Scoop install made the server get %v, want no request", requests)
	}
}

// failureCase is a failure of phpv self-update, with the release that
// causes it, and the texts that each language tells.
type failureCase struct {
	name    string
	current string

	// zips are the zips of the latest release, or nil for a zip of each
	// architecture.
	zips map[string][]byte

	// fail makes the server fail a file of the latest release.
	fail    func(release selfupdatetest.Release, server *selfupdatetest.Server)
	english consoletest.Template
	spanish consoletest.Template
}

// failureCases returns the failures of phpv self-update that depend on the
// release, and on the phpv that runs. A %s in a text stands for the URL of
// the releases.
func failureCases(t *testing.T) []failureCase {
	t.Helper()

	arch := runtime.GOARCH
	other := map[string]string{"amd64": "arm64", "arm64": "amd64"}[arch]
	zip := selfupdatetest.PhpvZip(t, newPhpv(t))

	return []failureCase{
		{
			name: "not_a_release", current: "",
			english: consoletest.Template{Message: "This phpv is (devel), which is not a release, so it cannot tell which release is newer", Hint: "Install phpv with the install script or with Scoop, then run `phpv self-update`"},
			spanish: consoletest.Template{Message: "Este phpv es (devel), que no es una versión publicada, así que no puede saber cuál es más reciente", Hint: "Instala phpv con el script de instalación o con Scoop y luego ejecuta `phpv self-update`"},
		},
		{
			name: "no_release_build", current: "v0.1.0", zips: map[string][]byte{other: zip},
			english: consoletest.Template{Message: "The latest release of phpv has no phpv.exe for " + arch, Hint: "Try again later, or report the release in the repository of phpv"},
			spanish: consoletest.Template{Message: "La última versión de phpv no tiene phpv.exe para " + arch, Hint: "Inténtalo más tarde, o avisa de la versión en el repositorio de phpv"},
		},
		{
			name: "no_phpv_exe_in_the_zip", current: "v0.1.0",
			zips:    map[string][]byte{arch: selfupdatetest.Zip(t, map[string]string{"LICENSE": "license"})},
			english: consoletest.Template{Message: "The latest release of phpv has no phpv.exe for " + arch, Hint: "Try again later, or report the release in the repository of phpv"},
			spanish: consoletest.Template{Message: "La última versión de phpv no tiene phpv.exe para " + arch, Hint: "Inténtalo más tarde, o avisa de la versión en el repositorio de phpv"},
		},
		{
			name: "checksums_download_fails", current: "v0.1.0",
			fail: func(_ selfupdatetest.Release, server *selfupdatetest.Server) {
				server.Fail(selfupdatetest.LatestChecksumsPath, selfupdatetest.ServerError)
			},
			english: consoletest.Template{Message: "Could not download %s/latest/download/checksums.txt", Hint: "Check the internet connection, and the proxy in HTTPS_PROXY, then try again"},
			spanish: consoletest.Template{Message: "No se pudo descargar %s/latest/download/checksums.txt", Hint: "Comprueba la conexión a internet y el proxy en HTTPS_PROXY y vuelve a intentarlo"},
		},
		{
			name: "zip_does_not_match_its_checksum", current: "v0.1.0",
			fail: func(release selfupdatetest.Release, server *selfupdatetest.Server) {
				server.Fail(release.ZipPath(arch), selfupdatetest.WrongChecksum)
			},
			english: consoletest.Template{Message: "%s/download/v0.1.1/phpv_0.1.1_windows_" + arch + ".zip does not match its SHA-256 checksum", Hint: "Run the command again, and if it fails again, check that no proxy changes the downloads"},
			spanish: consoletest.Template{Message: "%s/download/v0.1.1/phpv_0.1.1_windows_" + arch + ".zip no coincide con su suma SHA-256", Hint: "Vuelve a ejecutar el comando y, si falla de nuevo, comprueba que ningún proxy modifique las descargas"},
		},
	}
}

func TestSelfUpdate_ReportsEachFailureWithItsCodeAndTexts(t *testing.T) {
	t.Parallel()

	for _, tc := range failureCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			release := selfupdatetest.Release{Version: "v0.1.1", Zips: tc.zips}
			if release.Zips == nil {
				zip := selfupdatetest.PhpvZip(t, newPhpv(t))
				release.Zips = map[string][]byte{"amd64": zip, "arm64": zip}
			}

			m, server, exe := releaseMachineOf(t, tc.current, release)
			if tc.fail != nil {
				tc.fail(release, server)
			}

			assertFails(t, m, exe, tc)
		})
	}
}

// assertFails fails unless phpv self-update on m exits with 1, tells tc in
// each language and in its document, and leaves the folder of the phpv.exe
// at exe as it was.
func assertFails(t *testing.T, m machine, exe string, tc failureCase) {
	t.Helper()

	args := []string{"self-update"}

	assertOutput(t, args, m.run(args...), failed(1, tc.english.Fill(m.releasesURL)))
	assertOutput(t, args, m.in("es").run(args...), failed(1, tc.spanish.Fill(m.releasesURL)))

	got := m.run("self-update", "--json")
	if got.code != 1 || got.stderr != "" {
		t.Errorf("phpv self-update --json = exit %d, stderr %q, want exit 1 and nothing on stderr", got.code, got.stderr)
	}

	// The architecture is the one of the machine that runs the test.
	document := strings.ReplaceAll(strings.ReplaceAll(got.stdout, m.releasesURL, "<url>"), runtime.GOARCH, "<arch>")
	assertGolden(t, document)

	if data, err := os.ReadFile(exe); err != nil || string(data) != oldPhpv {
		t.Errorf("phpv.exe holds %q, %v after a failed update, want %q", data, err, oldPhpv)
	}

	if entries, err := os.ReadDir(filepath.Dir(exe)); err != nil || len(entries) != 1 {
		t.Errorf("the folder of phpv.exe holds %v, %v after a failed update, want phpv.exe alone", entries, err)
	}
}

func TestSelfUpdate_NeedsNoArgumentAndTellsBadUsageWithExitCode2(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		env     map[string]string
		args    []string
		message string
		hint    string
	}{
		{
			name: "an_argument", args: []string{"self-update", "v0.1.1"},
			message: `The number of arguments of "phpv self-update" must be 0`, hint: "Run phpv self-update --help",
		},
		{
			name: "an_argument_in_spanish", env: spanish(), args: []string{"self-update", "v0.1.1"},
			message: `El número de argumentos de "phpv self-update" debe ser 0`, hint: "Ejecuta phpv self-update --help",
		},
		{
			name: "an_unknown_flag", args: []string{"self-update", "--frobnicate"},
			message: `Unknown flag "--frobnicate"`, hint: "Run phpv self-update --help",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, server, exe := releaseMachine(t, "v0.1.0", "v0.1.1")
			for name, value := range tc.env {
				m = m.withEnv(name, value)
			}

			assertOutput(t, tc.args, m.run(tc.args...), failed(2, consoletest.ErrorBlock(tc.message, tc.hint)))
			assertJSON(t, m, tc.args, 2, errorJSON("usage", tc.message, tc.hint))

			if requests := server.Requests(); len(requests) != 0 {
				t.Errorf("phpv %v made the server get %v, want no request: a bad usage does no work", tc.args, requests)
			}

			if got, err := os.ReadFile(exe); err != nil || string(got) != oldPhpv {
				t.Errorf("phpv.exe holds %q, %v after a bad usage, want %q", got, err, oldPhpv)
			}
		})
	}
}

func TestSelfUpdate_APhpvFolderIsNoNeed(t *testing.T) {
	t.Parallel()

	m, _, exe := releaseMachine(t, "v0.1.0", "v0.1.1")
	m = m.withEnv("PHPV_HOME", "")

	assertShows(t, []string{"self-update"}, m.run("self-update"), 0, "DONE phpv updated from v0.1.0 to v0.1.1.")

	if got, err := os.ReadFile(exe); err != nil || string(got) != newPhpv(t) {
		t.Errorf("phpv.exe holds %q, %v after the update, want %q", got, err, newPhpv(t))
	}
}

func TestSelfUpdate_APhpvWithoutReleasesToReadMakesNoRequest(t *testing.T) {
	t.Parallel()

	m, server, exe := releaseMachine(t, "v0.1.0", "v0.1.1")
	m.releasesURL = ""

	got := m.run("self-update")
	if got.code != 1 || got.stdout != "" || got.stderr == "" {
		t.Errorf("phpv self-update without releases = %+v, want exit 1, an error and nothing on stdout", got)
	}

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("phpv self-update without releases made the server get %v, want no request", requests)
	}

	if data, err := os.ReadFile(exe); err != nil || string(data) != oldPhpv {
		t.Errorf("phpv.exe holds %q, %v, want %q", data, err, oldPhpv)
	}
}

func TestClean_EveryCommandButTheLauncherDeletesTheOldPhpv(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		program string
		args    []string
		deleted bool
	}{
		{name: "a_command", program: "phpv.exe", args: []string{"list"}, deleted: true},
		{name: "the_version", program: "phpv.exe", args: []string{"--version"}, deleted: true},
		{name: "a_command_that_fails", program: "phpv.exe", args: []string{"use", "9.9"}, deleted: true},
		{name: "the_launcher", program: "composer.exe", args: []string{"--version"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, _, exe := releaseMachine(t, "v0.1.1", "v0.1.1")
			exe = filepath.Join(filepath.Dir(exe), tc.program)
			m.executable = exe

			old := exe + ".old"
			if err := os.WriteFile(old, []byte(oldPhpv), 0o700); err != nil {
				t.Fatal(err)
			}

			m.run(tc.args...)

			_, err := os.Stat(old)
			if gone := os.IsNotExist(err); gone != tc.deleted {
				t.Errorf("after phpv %v, %s is gone = %v, want %v", tc.args, filepath.Base(old), gone, tc.deleted)
			}
		})
	}
}
