package app_test

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

const (
	// notTheRuntime is the line of a file that Microsoft signed and that is
	// not the installer of the Redistributable.
	notTheRuntime = "WARNING The file that phpv downloaded is signed by Microsoft Corporation but is not the installer of the Visual C++ Redistributable, " +
		"so phpv deleted it without running it."

	// notTheRuntimeES is the same line in Spanish.
	notTheRuntimeES = "AVISO El archivo que phpv descargó está firmado por Microsoft Corporation, pero no es el instalador del Visual C++ Redistributable, " +
		"así que phpv lo eliminó sin ejecutarlo."
)

func TestVCRuntime_AnotherSignedProgramNeverRunsAndIsDeleted(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		lang string
		want func(w *vcWindows) []string
	}{
		{name: "english", lang: "en", want: func(w *vcWindows) []string {
			return append(append([]string{vcMissing, notTheRuntime}, vcWarning(w)...), alreadyInstalled)
		}},
		{name: "spanish", lang: "es", want: func(w *vcWindows) []string {
			return []string{
				"AVISO PHP 8.5 necesita el Visual C++ Redistributable 14.40 o posterior, y Windows no tiene ninguno.", notTheRuntimeES,
				"AVISO PHP 8.5 no arranca sin el Visual C++ Redistributable.", "→ Instálalo desde " + w.url,
				"LISTO PHP 8.5.13 ya está instalada.",
			}
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := lackingRuntime(t, vcWindows{original: "Cmd.Exe.MUI"}).in(tc.lang)

			install := []string{"install", "8.5", "--yes"}
			assertShowsWithStderr(t, install, m.run(install...), run{}, tc.want(m.windows)...)

			assertInstallerRan(t, m.windows, 0)

			if diff := cmp.Diff(m.windows.verified, m.windows.named); diff != "" {
				t.Errorf("the files whose name phpv read (-checked +named):\n%s", diff)
			}
		})
	}
}

func TestVCRuntime_FirstInstallStopsWhenTheFileIsNotTheInstaller(t *testing.T) {
	t.Parallel()

	build := fakeBuild(t, "8.5.13", "")
	m, _ := newMachine(t, nil).serve(t, build)
	m.windows = newVCWindows(t, vcWindows{original: "Cmd.Exe.MUI"})

	const message = "PHP 8.5 needs the Visual C++ Redistributable 14.40 or newer, and Windows has none"

	install := []string{"install", "8.5", "--yes"}
	hint := "Install it from " + m.windows.url + ", then run the command again"

	assertShowsWithStderr(t, install, m.run(install...), run{code: 1, stderr: consoletest.ErrorBlock(message, hint)},
		"INFO Installing PHP 8.5.13 for Windows x64.", vcMissing, notTheRuntime)
	assertJSON(t, m, install, 1, errorJSON("vc_runtime_missing", message, hint))

	if _, err := os.Stat(m.version("8.5")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of 8.5 after phpv install stopped on the installer: %v", err)
	}

	if len(m.windows.runs) != 0 {
		t.Errorf("phpv ran %q as administrator, want no run of a file that is not the installer", m.windows.runs)
	}
}

func TestVCRuntime_JSONHoldsTheOutcomeOfAFileThatIsNotTheInstaller(t *testing.T) {
	t.Parallel()

	m := lackingRuntime(t, vcWindows{original: "Cmd.Exe.MUI"})

	assertJSON(t, m, []string{"install", "8.5", "--yes"}, 0, map[string]any{
		"minor": "8.5", "patch": "8.5.13", "path": m.version("8.5"), "already_installed": true, "repaired": false, "backup": nil, "active": true, "activated": false, "source": "", "notices": []any{},
		"vc_runtime": map[string]any{"needed": "14.40", "installed": "", "enough": false, "outcome": "not_the_runtime"},
		"composer":   presentComposer(),
	})

	if len(m.windows.runs) != 0 {
		t.Errorf("phpv ran %q as administrator, want no run of a file that is not the installer", m.windows.runs)
	}
}

func TestVCRuntime_UpdateKeepsEveryPatchWhenTheFileIsNotTheInstaller(t *testing.T) {
	t.Parallel()

	m, _, _ := outdatedMachine(t)
	m.windows = newVCWindows(t, vcWindows{original: "Cmd.Exe.MUI"})

	update := []string{"update", "--yes"}
	assertShowsWithStderr(t, update, m.run(update...), run{code: 1},
		keptForRuntime(m.windows, "WARNING PHP 8.4 needs the Visual C++ Redistributable 14.40 or newer, and Windows has none.", notTheRuntime)...)

	assertPrintedGolden(t, m.run("list"))

	if len(m.windows.runs) != 0 {
		t.Errorf("phpv update ran %q as administrator, want no run of a file that is not the installer", m.windows.runs)
	}
}
