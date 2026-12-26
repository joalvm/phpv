package app_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

const (
	// savedLayer is what the user writes in the copy of the global layer
	// of the machine: gd off and a memory limit of 512M, the rest as it
	// was.
	savedLayer = "[extensions]\ncurl = true\nfileinfo = true\ngd = false\nintl = true\nmbstring = true\n" +
		"openssl = true\nsodium = true\nzip = true\n\n[settings]\nmemory_limit = \"512M\"\n"
	// brokenLayer breaks a rule of the layer format: a setting is not an
	// array.
	brokenLayer = "[settings]\nmemory_limit = []\n"
)

// reopenQuestion is what phpv asks after it names the problem of a copy.
func reopenQuestion() string {
	return consoletest.Question("Open the copy again to fix it?", "[yes/no]")
}

// brokenCopy is the problem that phpv names when the copy that the editor
// saved cannot be a layer. The copy lives in a folder that phpv names at
// random, so the message takes its path from stderr, and the test fails
// unless it is the global.toml of a phpv-edit folder.
func brokenCopy(t *testing.T, stderr string) string {
	t.Helper()

	path := regexp.MustCompile(`\S*phpv-edit-\d+[\\/]global\.toml`).FindString(stderr)
	if path == "" {
		t.Fatalf("stderr = %q, want it to name the global.toml of a phpv-edit folder", stderr)
	}

	return "Your settings in " + consoletest.Piece(path) + " cannot be used at \"memory_limit\": it is an array"
}

func TestIniEdit_ChangesTheLayerAndRegeneratesEveryVersion(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	fake := platformtest.NewFakeEditor(t, savedLayer)

	edit := []string{"ini", "edit"}
	assertShows(t, edit, m.withEditor(fake).run(edit...), 0,
		openingCopy, "Check the copy", "DONE", "php.ini of 8.4", "DONE", "php.ini of 8.5", "DONE",
		"DONE Your settings were applied to 2 versions.")

	if layer := m.layerText(t, ""); layer != savedLayer {
		t.Errorf("the global layer after phpv ini edit = %q, want the saved copy: %q", layer, savedLayer)
	}

	for _, minor := range []string{"8.4", "8.5"} {
		if ini := m.iniOf(t, minor); !strings.Contains(ini, "\nmemory_limit = 512M\n") {
			t.Errorf("the php.ini of %s after phpv ini edit = %q, want memory_limit = 512M", minor, ini)
		}
	}

	if fake.Runs() != 1 {
		t.Errorf("the editor ran %d times, want 1", fake.Runs())
	}
}

func TestIniEdit_PrintsItsDocument(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	fake := platformtest.NewFakeEditor(t, savedLayer)

	got := m.withEditor(fake).run("ini", "edit", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini edit --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, m.withoutRoot(got.stdout))
}

func TestIniEdit_OfOneVersionWritesItsLayerInSpanish(t *testing.T) {
	t.Parallel()

	m := extMachine(t).in("es")
	fake := platformtest.NewFakeEditor(t, "[extensions]\n\n[settings]\npost_max_size = \"20M\"\n")

	edit := []string{"ini", "edit", "--php", "8.5"}
	assertShows(t, edit, m.withEditor(fake).run(edit...), 0,
		"INFO Abriendo una copia de tus ajustes de PHP 8.5 en tu editor de texto.", "Comprobar la copia", "LISTO",
		"php.ini de 8.5", "LISTO", "LISTO Tus ajustes se aplicaron a 1 versión.")

	if layer := m.layerText(t, "8.5"); !strings.Contains(layer, "post_max_size") {
		t.Errorf("the layer of 8.5 after phpv ini edit --php 8.5 = %q, want post_max_size", layer)
	}
}

func TestIniEdit_ACopyLeftAsItWasWritesNothing(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	fake := platformtest.NewFakeEditor(t, platformtest.Keep)

	edit := []string{"ini", "edit"}
	ini := m.iniOf(t, "8.4")

	assertShows(t, edit, m.withEditor(fake).run(edit...), 0, "DONE The copy did not change, so nothing was written.")
	assertShows(t, edit, m.in("es").withEditor(fake).run(edit...), 0, "LISTO La copia no cambió, así que no se escribió nada.")

	if after := m.iniOf(t, "8.4"); after != ini {
		t.Errorf("the php.ini of 8.4 after a copy left as it was = %q, want it as it was: %q", after, ini)
	}
}

// machineWithAStaleIni returns a machine whose global layer turns gd on, and
// whose php.ini of 8.4 is what it said before: what a rename that failed
// leaves behind.
func machineWithAStaleIni(t *testing.T) machine {
	t.Helper()

	m := extMachine(t)
	old := m.iniOf(t, "8.4")

	m.succeed(t, "ext", "enable", "gd")

	if err := os.WriteFile(filepath.Join(m.version("8.4"), "php.ini"), []byte(old), 0o600); err != nil {
		t.Fatalf("restore the php.ini of 8.4: %v", err)
	}

	return m
}

func TestIniEdit_AnUnchangedCopyRegeneratesAPHPIniThatTheLayerLeftBehind(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, lang string
		lines      []string
	}{
		{name: "english", lang: "en", lines: []string{
			openingCopy, "php.ini of 8.4", "ms DONE", "DONE Your settings did not change, and the php.ini above were written again.",
		}},
		{name: "spanish", lang: "es", lines: []string{
			"INFO Abriendo una copia de tus ajustes en tu editor de texto.",
			"php.ini de 8.4", "ms LISTO", "LISTO Tus ajustes no cambiaron, y los php.ini de arriba se escribieron de nuevo.",
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := machineWithAStaleIni(t).in(tc.lang)
			fake := platformtest.NewFakeEditor(t, platformtest.Keep)

			edit := []string{"ini", "edit"}
			assertShows(t, edit, m.withEditor(fake).run(edit...), 0, tc.lines...)

			if ini := m.iniOf(t, "8.4"); !strings.Contains(ini, "\nextension=php_gd.dll\n") {
				t.Errorf("the php.ini of 8.4 after phpv ini edit left as it was = %q, want gd on", ini)
			}
		})
	}
}

func TestIniEdit_PrintsTheVersionsOfAnUnchangedCopyInItsDocument(t *testing.T) {
	t.Parallel()

	m := machineWithAStaleIni(t)
	fake := platformtest.NewFakeEditor(t, platformtest.Keep)

	got := m.withEditor(fake).run("ini", "edit", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini edit --json (unchanged) = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, m.withoutRoot(got.stdout))
}

func TestIniEdit_ABrokenCopyAnsweredYesIsOpenedAgain(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	m.typed = typed("y\n")
	fake := platformtest.NewFakeEditor(t, brokenLayer, savedLayer)

	got := m.withEditor(fake).run("ini", "edit")

	wantErr := consoletest.Explained(brokenCopy(t, got.stderr)) + reopenQuestion()
	assertShowsWithStderr(t, []string{"ini", "edit"}, got, run{stderr: wantErr}, openingCopy, "Check the copy", "FAILED", "Check the copy", "DONE", "2 versions.")

	if fake.Runs() != 2 || fake.Saw(t, 2) != brokenLayer {
		t.Errorf("the editor ran %d times and saw %q the second time, want 2 runs and the same broken copy", fake.Runs(), fake.Saw(t, 2))
	}

	if layer := m.layerText(t, ""); layer != savedLayer {
		t.Errorf("the global layer after the copy was fixed = %q, want %q", layer, savedLayer)
	}
}

func TestIniEdit_ABrokenCopyThatNobodyOpensAgainChangesNothing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		m     machine
		flags []string

		// before is what phpv prints before the error: nothing, or the
		// problem and the question when it asks to open the copy again.
		before func(problem string) string
	}{
		{name: "no_terminal", m: extMachine(t), before: nothing},
		{name: "answered_no", m: withTyped(extMachine(t), "n\n"), before: askedToOpenAgain},
		{name: "yes_flag_set", m: extMachine(t), flags: []string{"--yes"}, before: nothing},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			layer := tc.m.layerText(t, "")
			fake := platformtest.NewFakeEditor(t, brokenLayer, savedLayer)
			args := append([]string{"ini", "edit"}, tc.flags...)

			got := tc.m.withEditor(fake).run(args...)
			assertBrokenCopyEnds(t, args, got, tc.before, fake.Opened(t, 1))

			if fake.Runs() != 1 {
				t.Errorf("the editor ran %d times, want 1: nobody asked to open the copy again", fake.Runs())
			}

			if after := tc.m.layerText(t, ""); after != layer {
				t.Errorf("the global layer after a broken copy = %q, want it as it was: %q", after, layer)
			}
		})
	}
}

// nothing is what phpv prints before the error of a broken copy when it asks
// nothing.
func nothing(string) string { return "" }

// askedToOpenAgain is what phpv prints before the error of a broken copy when
// it names the problem and asks to open the copy again.
func askedToOpenAgain(problem string) string {
	return consoletest.Explained(problem) + reopenQuestion()
}

// assertBrokenCopyEnds fails unless got is the end of a phpv ini edit whose
// copy stays broken: exit 1, a failed check as the last line of stdout, and
// the layer_invalid error on stderr, after what before prints for the problem, with the note of where the
// copy is kept.
func assertBrokenCopyEnds(t *testing.T, args []string, got run, before func(problem string) string, kept string) {
	t.Helper()

	problem := brokenCopy(t, got.stderr)
	want := before(problem) + consoletest.ErrorBlock(problem, "Fix the file, or move it away, then run the command again. What you wrote is in "+kept)

	if got.code != 1 || !endsInFailedCheck(got.stdout) || got.stderr != want {
		t.Errorf("phpv %v with a broken copy = %+v, want exit 1, %q", args, got, want)
	}
}

// openingCopy is what phpv says before a text editor that waits opens the
// copy of the settings for every version.
const openingCopy = "INFO Opening a copy of your settings for every version in your text editor."

// endsInFailedCheck reports whether stdout ends in the step that says the copy
// did not pass its checks, so no result follows it.
func endsInFailedCheck(stdout string) bool {
	return strings.HasSuffix(consoletest.Collapsed(stdout), "Check the copy FAILED")
}

// withTyped returns the machine whose stdin is a terminal where the user
// types text.
func withTyped(m machine, text string) machine {
	m.typed = typed(text)

	return m
}

func TestIniEdit_APHPThatDoesNotStartWithTheCopyChangesNothing(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	layer := m.layerText(t, "")
	ini := m.iniOf(t, "8.5")
	fake := platformtest.NewFakeEditor(t, "[settings]\n\"phpv_test.startup_error\" = \"broken on purpose\"\n")

	got := m.withEditor(fake).run("ini", "edit")

	if got.code != 1 || !endsInFailedCheck(got.stdout) || got.stderr != startupFailedAfterEdit("8.4", fake.Opened(t, 1)) {
		t.Errorf("phpv ini edit with a copy that stops PHP = %+v, want exit 1 and PHP's line", got)
	}

	if after := m.layerText(t, ""); after != layer {
		t.Errorf("the global layer after it = %q, want it as it was: %q", after, layer)
	}

	if after := m.iniOf(t, "8.5"); after != ini {
		t.Errorf("the php.ini of 8.5 after it = %q, want it as it was: %q", after, ini)
	}
}

func TestIniEdit_AHandEditedPHPIniStopsTheCommandBeforeTheEditorOpensUnlessForced(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	fake := platformtest.NewFakeEditor(t, savedLayer)

	if err := os.WriteFile(filepath.Join(m.version("8.4"), "php.ini"), []byte("; my own php.ini\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	edit := []string{"ini", "edit"}
	assertOutput(t, edit, m.withEditor(fake).run(edit...), failed(1, consoletest.ErrorBlock("Someone edited the php.ini of PHP 8.4 by hand", "Keep the edits with phpv ini import, or run the command again with --force, which replaces the php.ini and keeps a copy of it")))

	if fake.Runs() != 0 {
		t.Errorf("the editor ran %d times, want 0: the user never edits in vain", fake.Runs())
	}

	forced := append(edit, "--force")
	assertShows(t, forced, m.withEditor(fake).run(forced...), 0, "Check the copy", "php.ini of 8.4", "DONE", "php.ini of 8.5", "DONE")
}

// TestIniEdit_EachErrorHasItsExitCodeAndText runs each command on a machine
// of its own: a command takes the lock of its phpv folder, so commands that
// share a machine, and run in parallel, wait for one another, and a loaded
// computer makes one wait past the 10 seconds of the lock. None of them
// needs an installed PHP to stop before the editor.
func TestIniEdit_EachErrorHasItsExitCodeAndText(t *testing.T) {
	t.Parallel()

	fake := platformtest.NewFakeEditor(t, savedLayer)
	withFake := func(m machine) machine { return m.withEditor(fake) }
	noEditor := func(m machine) machine { return m.withEnv("EDITOR", "") }

	tests := []struct {
		name  string
		setup func(machine) machine
		args  []string
		want  run
	}{
		{
			name:  "an_argument",
			setup: withFake,
			args:  []string{"ini", "edit", "memory_limit"},
			want:  failed(2, consoletest.ErrorBlock("The number of arguments of \"phpv ini edit\" must be 0", "Run phpv ini edit --help")),
		},
		{
			name:  "not_a_version",
			setup: withFake,
			args:  []string{"ini", "edit", "--php", "8"},
			want:  failed(2, consoletest.ErrorBlock("\"8\" is not a minor version of PHP", "Give a minor version, like 8.5")),
		},
		{
			name:  "version_not_installed",
			setup: withFake,
			args:  []string{"ini", "edit", "--php", "8.3"},
			want:  failed(1, consoletest.ErrorBlock("PHP 8.3 is not installed", "Install it with phpv install 8.3")),
		},
		{
			name:  "no_editor_without_a_terminal",
			setup: noEditor,
			args:  []string{"ini", "edit"},
			want:  failed(1, consoletest.ErrorBlock("There is no text editor to open your settings in", "Set EDITOR to a program that waits until you close the file, like code --wait. "+"Without EDITOR, phpv opens Notepad, in a terminal and without --json and --yes")),
		},
		{
			name:  "no_editor_with_yes",
			setup: func(m machine) machine { return withTyped(noEditor(m), "y\n") },
			args:  []string{"ini", "edit", "--yes"},
			want:  failed(1, consoletest.ErrorBlock("There is no text editor to open your settings in", "Set EDITOR to a program that waits until you close the file, like code --wait. "+"Without EDITOR, phpv opens Notepad, in a terminal and without --json and --yes")),
		},
		{
			name:  "editor_that_does_not_exist",
			setup: func(m machine) machine { return m.withEnv("EDITOR", "phpv-no-such-editor") },
			args:  []string{"ini", "edit"},
			// phpv says where the copy opens before it runs the editor.
			want: run{
				code:   1,
				stdout: "\n  INFO  Opening a copy of your settings for every version in your text editor.\n",
				stderr: consoletest.ErrorBlock("The text editor phpv-no-such-editor did not start or ended with an error", "Check the EDITOR environment variable, or unset it to use Notepad"),
			},
		},
		{
			name:  "no_editor_in_spanish",
			setup: func(m machine) machine { return noEditor(m.in("es")) },
			args:  []string{"ini", "edit"},
			want:  failed(1, consoletest.ErrorBlock("No hay un editor de texto en el que abrir tus ajustes", "Define EDITOR con un programa que espere hasta que cierres el archivo, como code --wait. "+"Sin EDITOR, phpv abre el Bloc de notas, en una terminal y sin --json ni --yes")),
		},
	}

	// The group ends when its parallel subtests do, so the count below
	// sees every command.
	t.Run("commands", func(t *testing.T) {
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				assertOutput(t, tc.args, tc.setup(newMachine(t, nil)).run(tc.args...), tc.want)
			})
		}
	})

	if fake.Runs() != 0 {
		t.Errorf("the editor ran %d times, want 0: each command stopped before it", fake.Runs())
	}

	jsonArgs := []string{"ini", "edit", "--json"}
	assertJSON(t, noEditor(newMachine(t, nil)), jsonArgs[:2], 1, errorJSON("no_editor", "There is no text editor to open your settings in",
		"Set EDITOR to a program that waits until you close the file, like code --wait. "+
			"Without EDITOR, phpv opens Notepad, in a terminal and without --json and --yes"))
}

func TestIniEdit_PrintsItsHelpInEnglish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, nil, "ini", "edit", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini edit --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestIniEdit_PrintsItsHelpInSpanish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, spanish(), "ini", "edit", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini edit --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}
