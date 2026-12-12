package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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

func TestIniEdit_ChangesTheLayerAndRegeneratesEveryVersion(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	fake := platformtest.NewFakeEditor(t, savedLayer)

	edit := []string{"ini", "edit"}
	want := "gd: off in the global layer\nmemory_limit: set to \"512M\" in the global layer\nphp.ini regenerated: 8.4, 8.5\n"
	assertOutput(t, edit, m.withEditor(fake).run(edit...), printed(want))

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
	assertOutput(t, edit, m.withEditor(fake).run(edit...), printed("post_max_size: valor \"20M\" en la capa de PHP 8.5\nphp.ini regenerado: 8.5\n"))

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

	assertOutput(t, edit, m.withEditor(fake).run(edit...), printed("The copy did not change, so nothing was written\n"))
	assertOutput(t, edit, m.in("es").withEditor(fake).run(edit...), printed("La copia no cambió, así que no se escribió nada\n"))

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
		name string
		lang string
		want string
	}{
		{
			name: "english", lang: "en",
			want: "The copy did not change, so the layer was not written\nphp.ini regenerated: 8.4\n",
		},
		{
			name: "spanish", lang: "es",
			want: "La copia no cambió, así que la capa no se escribió\nphp.ini regenerado: 8.4\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := machineWithAStaleIni(t).in(tc.lang)
			fake := platformtest.NewFakeEditor(t, platformtest.Keep)

			edit := []string{"ini", "edit"}
			assertOutput(t, edit, m.withEditor(fake).run(edit...), printed(tc.want))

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

	wantErr := "cannot be used at \"memory_limit\": it is an array.\nOpen the copy again to fix it? [Y/n] "
	if got.code != 0 || !strings.HasPrefix(got.stderr, "phpv: the layer ") || !strings.HasSuffix(got.stderr, wantErr) ||
		!strings.HasPrefix(got.stdout, "gd: off in the global layer\n") {
		t.Errorf("phpv ini edit with a broken copy answered yes = %+v, want exit 0, the problem and the question on stderr, and the change on stdout", got)
	}

	if fake.Runs() != 2 || fake.Saw(t, 2) != brokenLayer {
		t.Errorf("the editor ran %d times and saw %q the second time, want 2 runs and the same broken copy", fake.Runs(), fake.Saw(t, 2))
	}

	if layer := m.layerText(t, ""); layer != savedLayer {
		t.Errorf("the global layer after the copy was fixed = %q, want %q", layer, savedLayer)
	}
}

func TestIniEdit_ABrokenCopyThatNobodyOpensAgainChangesNothing(t *testing.T) {
	t.Parallel()

	for name, m := range map[string]machine{
		"no_terminal":  extMachine(t),
		"answered_no":  withTyped(extMachine(t), "n\n"),
		"yes_flag_set": extMachine(t),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			layer := m.layerText(t, "")
			fake := platformtest.NewFakeEditor(t, brokenLayer, savedLayer)
			args := []string{"ini", "edit"}

			if name == "yes_flag_set" {
				args = append(args, "--yes")
			}

			got := m.withEditor(fake).run(args...)
			if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "cannot be used at \"memory_limit\": it is an array. Fix the layer, or move it away") {
				t.Errorf("phpv %v with a broken copy = %+v, want exit 1 and the layer_invalid error", args, got)
			}

			if fake.Runs() != 1 {
				t.Errorf("the editor ran %d times, want 1: nobody asked to open the copy again", fake.Runs())
			}

			if after := m.layerText(t, ""); after != layer {
				t.Errorf("the global layer after a broken copy = %q, want it as it was: %q", after, layer)
			}
		})
	}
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

	if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "phpv: PHP 8.4 does not start with its new php.ini: ") ||
		!strings.Contains(got.stderr, "PHP Startup: broken on purpose") {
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
	assertOutput(t, edit, m.withEditor(fake).run(edit...), failed(1, "phpv: someone edited the php.ini of PHP 8.4 by hand. "+
		"Keep the edits with phpv ini import, or run the command again with --force to overwrite them.\n"))

	if fake.Runs() != 0 {
		t.Errorf("the editor ran %d times, want 0: the user never edits in vain", fake.Runs())
	}

	forced := append(edit, "--force")
	if got := m.withEditor(fake).run(forced...); got.code != 0 || !strings.Contains(got.stdout, "php.ini regenerated: 8.4, 8.5") {
		t.Errorf("phpv ini edit --force = %+v, want the copy applied over the php.ini edited by hand", got)
	}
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
			want:  failed(2, "phpv: the number of arguments of \"phpv ini edit\" must be 0. Run phpv ini edit --help.\n"),
		},
		{
			name:  "not_a_version",
			setup: withFake,
			args:  []string{"ini", "edit", "--php", "8"},
			want:  failed(2, "phpv: \"8\" is not a minor version of PHP. Give a minor version, like 8.5.\n"),
		},
		{
			name:  "version_not_installed",
			setup: withFake,
			args:  []string{"ini", "edit", "--php", "8.3"},
			want:  failed(1, "phpv: PHP 8.3 is not installed. Install it with phpv install 8.3.\n"),
		},
		{
			name:  "no_editor_without_a_terminal",
			setup: noEditor,
			args:  []string{"ini", "edit"},
			want: failed(1, "phpv: there is no text editor to open the layer in. "+
				"Set EDITOR to a program that waits until you close the file, like code --wait. "+
				"Without EDITOR, phpv opens Notepad, in a terminal and without --json and --yes.\n"),
		},
		{
			name:  "no_editor_with_yes",
			setup: func(m machine) machine { return withTyped(noEditor(m), "y\n") },
			args:  []string{"ini", "edit", "--yes"},
			want: failed(1, "phpv: there is no text editor to open the layer in. "+
				"Set EDITOR to a program that waits until you close the file, like code --wait. "+
				"Without EDITOR, phpv opens Notepad, in a terminal and without --json and --yes.\n"),
		},
		{
			name:  "editor_that_does_not_exist",
			setup: func(m machine) machine { return m.withEnv("EDITOR", "phpv-no-such-editor") },
			args:  []string{"ini", "edit"},
			want: failed(1, "phpv: the text editor phpv-no-such-editor did not start or ended with an error. "+
				"Check the EDITOR environment variable, or unset it to use Notepad.\n"),
		},
		{
			name:  "no_editor_in_spanish",
			setup: func(m machine) machine { return noEditor(m.in("es")) },
			args:  []string{"ini", "edit"},
			want: failed(1, "phpv: no hay un editor de texto en el que abrir la capa. "+
				"Define EDITOR con un programa que espere hasta que cierres el archivo, como code --wait. "+
				"Sin EDITOR, phpv abre el Bloc de notas, en una terminal y sin --json ni --yes.\n"),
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
	assertJSON(t, noEditor(newMachine(t, nil)), jsonArgs[:2], 1, errorJSON("no_editor", "there is no text editor to open the layer in",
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
