package versions

import (
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// completeBuild returns the build of PHP 8.5.13 that has every DLL that the
// first global layer turns on, so installing it notices nothing.
func completeBuild(t *testing.T) phpbuildtest.Build {
	t.Helper()

	module := commonDLLs()
	module["intl"] = module["curl"]

	return fakeBuild(t, "8.5.13", "", module)
}

// withoutIntl returns the build of PHP 8.5.13 that has no php_intl.dll, so
// installing it notices that PHP skips intl.
func withoutIntl(t *testing.T) phpbuildtest.Build {
	t.Helper()

	return fakeBuild(t, "8.5.13", "", commonDLLs())
}

// installFolder returns a phpv folder that holds patches, where active is the
// active version and where downloads.php.net publishes build, and what
// builds the Service of phpv install on it. Its PATH holds current, and its
// Composer is there, so phpv warns of neither.
func installFolder(t *testing.T, patches map[string]string, active string, build func(*testing.T) phpbuildtest.Build) (home.Home, func() (*Service, error)) {
	t.Helper()

	h := newFolder(t, patches)
	if active != "" {
		activate(t, h, active)
	}

	writePhar(t, h, "a phar, so phpv offers no Composer")

	opts := installOptions(phpbuildtest.NewServer(t, build(t)))
	opts.SearchPath = h.CurrentPath()

	return h, serviceOf(h, opts)
}

// installScene returns the setup of a golden test of phpv install 8.5 on
// installFolder, where typed is what the user types at its questions.
func installScene(patches map[string]string, active string, typed *string, build func(*testing.T) phpbuildtest.Build) func(*testing.T) scene {
	return func(t *testing.T) scene {
		t.Helper()

		h, service := installFolder(t, patches, active, build)

		return scene{service: service, names: map[string]string{h.CurrentPath(): "<current>"}, typed: typed}
	}
}

func TestCommands_InstallShowsItsStepsAndAsksWhetherToSwitch(t *testing.T) {
	t.Parallel()

	assertLooks(t, func(t *testing.T) scene {
		t.Helper()

		h, service := installFolder(t, map[string]string{"8.4": "8.4.16"}, "8.4", withoutIntl)
		writeGlobalLayer(t, h, "[extensions]\nintl = true\n")

		return scene{service: service, typed: typed("\n")}
	}, "install", "8.5")
}

func TestCommands_InstallOfAFirstVersionActivatesItAndAsksNothing(t *testing.T) {
	t.Parallel()

	// The "no" that waits at stdin would be heard if phpv asked.
	assertEnglish(t, installScene(nil, "", typed("n\n"), completeBuild), "install", "8.5")
}

func TestCommands_InstallOfAnInstalledVersionNamesTheCommandThatUpdatesIt(t *testing.T) {
	t.Parallel()

	assertEnglish(t, installScene(map[string]string{"8.5": "8.5.13"}, "8.5", nil, completeBuild), "install", "8.5")
}

func TestCommands_InstallWarnsOfARealCurrentFolderAndLeavesTheVersionInactive(t *testing.T) {
	t.Parallel()

	assertEnglish(t, func(t *testing.T) scene {
		t.Helper()

		h, service := installFolder(t, nil, "", completeBuild)
		if err := os.MkdirAll(h.CurrentPath(), 0o750); err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() {
			if info, err := os.Lstat(h.CurrentPath()); err != nil || info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
				t.Errorf("current after phpv install 8.5 = %v, %v, want the real folder as it was", info, err)
			}
		})

		return scene{service: service, names: map[string]string{h.CurrentPath(): "<current>"}, typed: typed("y\n")}
	}, "install", "8.5")
}

func TestCommands_InstallBesideAnActiveVersionSwitchesOnlyWhenTheAnswerIsYes(t *testing.T) {
	t.Parallel()

	const question = "Use PHP 8.5 from now on?"

	tests := []struct {
		name  string
		typed *string
		args  []string

		// minor is the version that is active after the run, and asked tells
		// whether phpv asked.
		minor string
		asked bool
	}{
		{name: "enter_answers_yes", typed: typed("\n"), minor: "8.5", asked: true},
		{name: "answer_yes", typed: typed("y\n"), minor: "8.5", asked: true},
		{name: "answer_no", typed: typed("n\n"), minor: "8.4", asked: true},
		{name: "end_of_input", typed: typed(""), minor: "8.4", asked: true},
		{name: "yes_flag_asks_nothing", typed: typed(""), args: []string{"--yes"}, minor: "8.5"},
		{name: "no_terminal_asks_nothing", minor: "8.4"},
		{name: "json_with_yes_flag", typed: typed(""), args: []string{"--json", "--yes"}, minor: "8.5"},
		{name: "json_asks_nothing", typed: typed("y\n"), args: []string{"--json"}, minor: "8.4"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, service := installFolder(t, map[string]string{"8.4": "8.4.16"}, "8.4", completeBuild)
			got := runInTerminal(t, i18n.English, tc.typed, service, append([]string{"install", "8.5"}, tc.args...)...)

			assertCurrent(t, h, tc.minor)

			if got.code != 0 || strings.Contains(got.stderr, question) != tc.asked {
				t.Errorf("phpv install 8.5 %q = %+v, want exit 0 and the question asked: %v", tc.args, got, tc.asked)
			}

			assertSwitched(t, tc.args, got, tc.minor)
		})
	}
}

// assertSwitched fails unless the output of phpv install 8.5 with args says
// that 8.5 became the active version when minor is 8.5, and that it did not
// otherwise: in its document with --json, in its text without.
func assertSwitched(t *testing.T, args []string, got commandRun, minor string) {
	t.Helper()

	switched := minor == "8.5"

	if slices.Contains(args, "--json") {
		var document struct{ Active, Activated bool }
		if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || document.Active != switched || document.Activated != switched {
			t.Errorf("phpv install 8.5 %q printed %q (%v), want a document with active and activated %v", args, got.stdout, err, switched)
		}

		return
	}

	if line := "PHP 8.5.13 is the active version."; strings.Contains(got.stdout, line) != switched {
		t.Errorf("phpv install 8.5 %q printed %q, want %q: %v", args, got.stdout, line, switched)
	}
}

// collapsed returns text with each run of white space, a line break
// included, as one space: a sentence that the terminal wraps reads whole.
func collapsed(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func TestCommands_InstallThatFailsPrintsTheStepsBeforeItAndLeavesNothing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		extra string
		layer string
		fail  phpbuildtest.Failure

		// done is the last step that stdout holds, and next the one that it
		// does not, because the install failed before it.
		done, next string
	}{
		{name: "server_error", fail: phpbuildtest.ServerError, done: "Installing PHP 8.5.13", next: "Download the zip"},
		{name: "wrong_checksum", fail: phpbuildtest.WrongChecksum, done: "Installing PHP 8.5.13", next: "Download the zip"},
		{name: "php_does_not_start", extra: "phpv_test.startup_error = broken on purpose\n", done: "Check its SHA-256", next: "Write and check php.ini"},
		{name: "missing_dll", layer: "[extensions]\nxdebug = true\n", done: "Check its SHA-256", next: "Write and check php.ini"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, nil)
			if tc.layer != "" {
				writeLayer(t, h, "8.5", tc.layer)
			}

			build := fakeBuild(t, "8.5.13", tc.extra, commonDLLs())
			server := phpbuildtest.NewServer(t, build)

			if tc.fail != 0 {
				server.Fail(build.Path(), tc.fail)
			}

			got := runCommand(t, i18n.English, installService(h, server), "install", "8.5")

			if got.code != 1 || !strings.Contains(got.stdout, tc.done) || strings.Contains(got.stdout, tc.next) || got.stderr == "" {
				t.Errorf("phpv install 8.5 = %+v, want exit 1, an error on stderr, and stdout with %q and without %q", got, tc.done, tc.next)
			}

			assertNotInstalled(t, h, "8.5")
		})
	}
}
