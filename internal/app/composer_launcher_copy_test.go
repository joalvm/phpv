package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/console/consoletest"
)

// copiedLauncher is the content that the phpv binary of these tests has, so
// the composer.exe that a command copies is told from the one that was there.
const copiedLauncher = "the phpv binary that runs"

// launcherScene is a command that installs or updates Composer, and the
// machine it runs on: a new one for each run, since a command changes it.
type launcherScene struct {
	name string
	args []string

	// machine builds the machine, with no bin folder.
	machine func(t *testing.T) machine

	// installs reports that the command is phpv install or phpv update, whose
	// Composer is a step that never changes their exit code, and not a phpv
	// composer command.
	installs bool

	// retry is the command that the warning of the step says to run again.
	retry string
}

// launcherScenes returns every command that installs or updates Composer.
func launcherScenes() []launcherScene {
	return []launcherScene{
		{
			name: "composer_install", args: []string{"composer", "install"},
			machine: func(t *testing.T) machine {
				t.Helper()

				m, _ := composerMachine(t)

				return m
			},
		},
		{
			name: "composer_install_with_composer_phar_there", args: []string{"composer", "install"},
			machine: func(t *testing.T) machine {
				t.Helper()

				m, _ := composerMachine(t)
				writePhar(t, m)

				return m
			},
		},
		{
			name: "composer_update_that_replaces", args: []string{"composer", "update"},
			machine: func(t *testing.T) machine {
				t.Helper()

				m, _ := updateMachine(t, versionPhar("2.10.0")...)

				return m
			},
		},
		{
			name: "composer_update_that_finds_it_up_to_date", args: []string{"composer", "update"},
			machine: func(t *testing.T) machine {
				t.Helper()

				m, _ := updateMachine(t, versionPhar("2.11.4")...)

				return m
			},
		},
		{
			name: "install_that_installs_composer", args: []string{"install", "8.5", "--yes"}, installs: true, retry: "phpv composer install",
			machine: func(t *testing.T) machine {
				t.Helper()

				m, _, _ := firstInstallMachine(t)

				return m
			},
		},
		{
			name: "update_that_updates_composer", args: []string{"update"}, installs: true, retry: "phpv composer update",
			machine: func(t *testing.T) machine {
				t.Helper()

				m, _, _ := outdatedMachine(t)

				server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
				m.composerURL = server.URL
				writePharOf(t, m, "a composer.phar of a version that phpv cannot read")

				return m
			},
		},
	}
}

// writeRunningPhpv writes the phpv binary of a run, a file of its own, and
// returns its path.
func writeRunningPhpv(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "phpv.exe")
	if err := os.WriteFile(path, []byte(copiedLauncher), 0o700); err != nil {
		t.Fatal(err)
	}

	return path
}

// sameAs returns what a run printed with the phpv folder and the servers of
// m left out, so the runs of two machines that did the same compare equal.
func (m machine) sameAs(r run) run {
	clean := func(text string) string {
		for _, url := range []string{m.composerURL, m.downloadsURL} {
			if url != "" {
				text = strings.ReplaceAll(text, url, "<url>")
			}
		}

		return m.withoutRoot(text)
	}

	r.stdout, r.stderr = clean(r.stdout), clean(r.stderr)

	return r
}

func TestComposerLauncher_InstallingOrUpdatingComposerCopiesItAndPrintsTheSame(t *testing.T) {
	t.Parallel()

	modes := []struct {
		name  string
		flags []string
	}{
		{name: "text"},
		{name: "json", flags: []string{"--json"}},
	}

	for _, sc := range launcherScenes() {
		for _, mode := range modes {
			t.Run(sc.name+"_"+mode.name, func(t *testing.T) {
				t.Parallel()

				args := append(slices.Clone(sc.args), mode.flags...)
				control, copying := sc.machine(t), sc.machine(t)
				copying = copying.runningFrom(writeRunningPhpv(t), "v0.1.0")

				want, got := control.sameAs(control.run(args...)), copying.sameAs(copying.run(args...))
				if got != want {
					t.Errorf("phpv %v with a launcher to copy = %+v, want what it prints on a machine that copies none, %+v", args, got, want)
				}

				if got.code != 0 {
					t.Fatalf("phpv %v = exit %d, stderr %q, want exit 0", args, got.code, got.stderr)
				}

				assertLauncherState(t, copying, copiedLauncher, "v0.1.0")
				assertLauncherState(t, control, "", "")
			})
		}
	}
}

func TestComposerLauncher_AnExistingLauncherStaysAsItIs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string

		// version is the version of the running phpv, and held the one that the
		// version file of the launcher says. A phpv that is no release refreshes
		// no launcher, so the second case tests the command alone.
		version string
		held    string
	}{
		{name: "of_the_same_version", version: "v0.1.0", held: "v0.1.0"},
		{name: "of_another_build_than_the_running_one", version: "", held: "v0.0.9"},
	}

	for _, sc := range launcherScenes() {
		for _, tc := range tests {
			t.Run(sc.name+"_"+tc.name, func(t *testing.T) {
				t.Parallel()

				m := sc.machine(t)
				binary := staleLauncher(t, m, tc.held)

				got := m.runningFrom(binary, tc.version).run(sc.args...)
				if got.code != 0 {
					t.Fatalf("phpv %v = exit %d, stderr %q, want exit 0", sc.args, got.code, got.stderr)
				}

				assertLauncherState(t, m, "old launcher", tc.held)
			})
		}
	}
}

func TestComposerLauncher_ACopyThatFailsStopsAComposerCommandWithTheErrorOfTheFile(t *testing.T) {
	t.Parallel()

	english := consoletest.ErrorBlock("Something went wrong that phpv did not expect", "Run the command again with --verbose, and report what it prints as an issue of phpv on GitHub")
	spanish := consoletest.ErrorBlock("Algo salió mal y phpv no lo esperaba", "Vuelve a ejecutar el comando con --verbose y reporta lo que muestre como un issue de phpv en GitHub")

	for _, sc := range launcherScenes() {
		if sc.installs {
			continue
		}

		t.Run(sc.name, func(t *testing.T) {
			t.Parallel()

			m := sc.machine(t).runningFrom(filepath.Join(t.TempDir(), "gone", "phpv.exe"), "v0.1.0")

			assertOutput(t, sc.args, m.run(sc.args...), failed(1, english))
			assertOutput(t, sc.args, m.in("es").run(sc.args...), failed(1, spanish))
			assertJSON(t, m, sc.args, 1, errorJSON("unexpected", "Something went wrong that phpv did not expect",
				"Run the command again with --verbose, and report what it prints as an issue of phpv on GitHub"))
			assertLauncherState(t, m, "", "")
		})
	}
}

func TestComposerLauncher_ACopyThatFailsOnlyWarnsInInstallAndUpdate(t *testing.T) {
	t.Parallel()

	for _, sc := range launcherScenes() {
		if !sc.installs {
			continue
		}

		t.Run(sc.name, func(t *testing.T) {
			t.Parallel()

			gone := filepath.Join(t.TempDir(), "gone", "phpv.exe")
			control, m, forJSON := sc.machine(t), sc.machine(t).runningFrom(gone, "v0.1.0"), sc.machine(t).runningFrom(gone, "v0.1.0")

			got := m.run(sc.args...)
			assertShows(t, sc.args, got, control.run(sc.args...).code,
				"WARNING Something went wrong that phpv did not expect.", "→ Try again with "+sc.retry)

			if got.stderr != "" {
				t.Errorf("phpv %v with a launcher that cannot be copied printed %q on stderr, want the warning on stdout only", sc.args, got.stderr)
			}

			assertLauncherState(t, m, "", "")

			var document struct {
				Composer struct {
					Outcome string `json:"outcome"`
				} `json:"composer"`
			}

			asJSON := forJSON.run(append(slices.Clone(sc.args), "--json")...)
			if err := json.Unmarshal([]byte(asJSON.stdout), &document); err != nil || asJSON.code != got.code || document.Composer.Outcome != "failed" {
				t.Errorf("phpv %v --json = exit %d, stdout %q (%v), want exit %d and the outcome failed for composer", sc.args, asJSON.code, asJSON.stdout, err, got.code)
			}
		})
	}
}
