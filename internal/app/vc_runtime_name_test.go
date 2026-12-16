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
	notTheRuntime = "The file that phpv downloaded is signed by Microsoft Corporation but is not the installer of the Visual C++ Redistributable, " +
		"so phpv deleted it without running it.\n"

	// notTheRuntimeES is the same line in Spanish.
	notTheRuntimeES = "El archivo que phpv descargó está firmado por Microsoft Corporation, pero no es el instalador del Visual C++ Redistributable, " +
		"así que phpv lo eliminó sin ejecutarlo.\n"
)

func TestVCRuntime_AnotherSignedProgramNeverRunsAndIsDeleted(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		lang string
		want func(w *vcWindows) run
	}{
		{name: "english", lang: "en", want: func(w *vcWindows) run {
			return run{stdout: alreadyInstalled, stderr: vcMissing + downloadingInstaller(w) + notTheRuntime + vcWarning(w)}
		}},
		{name: "spanish", lang: "es", want: func(w *vcWindows) run {
			return run{
				stdout: "PHP 8.5.13 ya está instalada. Ejecuta phpv update 8.5 para obtener su último parche.\n",
				stderr: "PHP 8.5 necesita el Visual C++ Redistributable 14.40 o posterior, y Windows no tiene ninguno.\n" +
					"Descargando " + w.url + ".\n" + notTheRuntimeES +
					"PHP 8.5 no arranca sin el Visual C++ Redistributable. Instálalo desde " + w.url + ".\n",
			}
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := lackingRuntime(t, vcWindows{original: "Cmd.Exe.MUI"}).in(tc.lang)

			install := []string{"install", "8.5", "--yes"}
			assertOutput(t, install, m.run(install...), tc.want(m.windows))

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
	m, server := newMachine(t, nil).serve(t, build)
	m.windows = newVCWindows(t, vcWindows{original: "Cmd.Exe.MUI"})

	const message = "PHP 8.5 needs the Visual C++ Redistributable 14.40 or newer, and Windows has none"

	install := []string{"install", "8.5", "--yes"}
	hint := "Install it from " + m.windows.url + ", then run the command again"

	assertOutput(t, install, m.run(install...), failed(1,
		"Downloading "+server.URL+build.Path()+".\n"+vcMissing+downloadingInstaller(m.windows)+notTheRuntime+
			consoletest.ErrorBlock(message, hint)))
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
		"minor": "8.5", "patch": "8.5.13", "path": m.version("8.5"), "already_installed": true, "active": true, "source": "", "notices": []any{},
		"vc_runtime": map[string]any{"needed": "14.40", "installed": "", "enough": false, "outcome": "not_the_runtime"},
		"composer":   presentComposer(),
	})

	if len(m.windows.runs) != 0 {
		t.Errorf("phpv ran %q as administrator, want no run of a file that is not the installer", m.windows.runs)
	}
}

func TestVCRuntime_UpdateKeepsEveryPatchWhenTheFileIsNotTheInstaller(t *testing.T) {
	t.Parallel()

	m, server, builds := outdatedMachine(t)
	m.windows = newVCWindows(t, vcWindows{original: "Cmd.Exe.MUI"})

	kept := func(minor, patch string) string {
		return "PHP " + minor + " keeps " + patch + ", because its new patch needs the Visual C++ Redistributable 14.40 or newer. " +
			"Install it from " + m.windows.url + ", then run phpv update " + minor + " again.\n"
	}

	update := []string{"update", "--yes"}
	assertOutput(t, update, m.run(update...), run{
		stdout: kept("8.4", "8.4.15") + kept("8.5", "8.5.12"),
		stderr: "Downloading " + server.URL + builds[0].Path() + ".\n" +
			"PHP 8.4 needs the Visual C++ Redistributable 14.40 or newer, and Windows has none.\n" +
			downloadingInstaller(m.windows) + notTheRuntime +
			"Downloading " + server.URL + builds[1].Path() + ".\n",
		code: 1,
	})

	assertOutput(t, []string{"list"}, m.run("list"), printed("  8.4  8.4.15\n* 8.5  8.5.12\n"))

	if len(m.windows.runs) != 0 {
		t.Errorf("phpv update ran %q as administrator, want no run of a file that is not the installer", m.windows.runs)
	}
}
