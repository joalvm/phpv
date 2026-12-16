package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
	"github.com/joalvm/phpv/internal/selfupdate/selfupdatetest"
)

// wingetMachine returns a machine whose running program sits in the folder
// of a package that WinGet installed, and the server that must never be
// asked.
func wingetMachine(t *testing.T) (machine, *selfupdatetest.Server, string) {
	t.Helper()

	m, server, exe := releaseMachine(t, "v0.1.0", "v0.1.1")

	key := platformtest.NewUninstallKey(t)
	key.Add("joalvm.phpv_Microsoft.Winget.Source_8wekyb3d8bbwe", map[string]string{
		"WinGetPackageIdentifier": "joalvm.phpv",
		"InstallLocation":         filepath.Dir(exe),
	})
	m.uninstallKey = key.Subkey

	return m, server, exe
}

func TestSelfUpdate_AWinGetInstallIsLeftToWinGet(t *testing.T) {
	t.Parallel()

	runs := map[string][]string{
		"en/text": {"INFO phpv was installed with WinGet.", "→ Update it with winget upgrade --id joalvm.phpv"},
		"en/json": nil,
		"es/text": {"INFO phpv se instaló con WinGet.", "→ Actualízalo con winget upgrade --id joalvm.phpv"},
		"es/json": nil,
	}

	for name, want := range runs {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			lang, kind, _ := strings.Cut(name, "/")
			assertLeftToWinGet(t, lang, kind, want)
		})
	}
}

// assertLeftToWinGet runs phpv in lang on a WinGet install, and fails unless
// it prints the lines of want, or its golden document when kind is json,
// exits 0, asks the server for nothing and leaves the phpv.exe that WinGet
// installed as it was.
func assertLeftToWinGet(t *testing.T, lang, kind string, want []string) {
	t.Helper()

	m, server, exe := wingetMachine(t)

	args := []string{"self-update"}
	if kind == "json" {
		args = append(args, "--json")
	}

	got := m.in(lang).run(args...)
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv %s on a WinGet install = exit %d, stderr %q, want exit 0 and nothing on stderr", strings.Join(args, " "), got.code, got.stderr)
	}

	if kind == "json" {
		assertGolden(t, got.stdout)
	} else {
		assertShows(t, args, got, 0, want...)
	}

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("phpv self-update on a WinGet install made the server get %v, want no request", requests)
	}

	if data, err := os.ReadFile(exe); err != nil || string(data) != oldPhpv {
		t.Errorf("phpv.exe holds %q, %v, want the phpv that WinGet installed, untouched", data, err)
	}
}

func TestSelfUpdate_ALauncherInUseLeavesASecondLine(t *testing.T) {
	t.Parallel()

	for _, lang := range []string{"en", "es"} {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()

			m, _, exe := releaseMachine(t, "v0.1.0", "v0.1.1")
			launcher := withLauncher(t, m, "v0.1.0")

			// A run that waits the two seconds of production finds the
			// launcher free after the trap's delay and copies it, which is
			// the failure.
			disarm := platformtest.TrapLongWaitOnTemp(filepath.Dir(launcher), platformtest.HoldOpen(t, launcher))
			got := m.in(lang).run("self-update")

			disarm()

			if got.code != 0 || got.stderr != "" {
				t.Errorf("phpv self-update with the launcher in use = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
			}

			want := []string{"WARNING Composer keeps the launcher in use. The next phpv command copies it.", "DONE phpv updated from v0.1.0 to v0.1.1."}
			if lang == "es" {
				want = []string{"AVISO Composer mantiene en uso el lanzador. El siguiente comando de phpv lo copia.", "LISTO phpv se actualizó de v0.1.0 a v0.1.1."}
			}

			assertShows(t, []string{"self-update"}, got, 0, want...)
			assertLauncherState(t, m, "the old launcher", "v0.1.0")

			if data, err := os.ReadFile(exe); err != nil || string(data) != newPhpv(t) {
				t.Errorf("phpv.exe holds %q, %v, want the new phpv: the update is done", data, err)
			}
		})
	}
}

func TestSelfUpdate_ALauncherInUseIsNoCopyInTheDocumentAndTheVerboseRunSaysWhy(t *testing.T) {
	t.Parallel()

	m, _, _ := releaseMachine(t, "v0.1.0", "v0.1.1")
	launcher := withLauncher(t, m, "v0.1.0")
	disarm := platformtest.TrapLongWaitOnTemp(filepath.Dir(launcher), platformtest.HoldOpen(t, launcher))
	got := m.run("self-update", "--json", "--verbose")

	disarm()

	// The detail breaks its lines at the spaces of the path, so it is read as one line.
	detail := strings.Join(strings.Fields(got.stderr), " ")
	if got.code != 0 || !strings.Contains(detail, "could not copy the new phpv as the Composer launcher") || !strings.Contains(detail, launcher) {
		t.Errorf("phpv self-update --json --verbose with the launcher in use = exit %d, stderr %q, want exit 0 and the reason on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestSelfUpdate_AnOldPhpvInUseStopsTheUpdateWithItsFile(t *testing.T) {
	t.Parallel()

	m, server, exe := releaseMachine(t, "v0.1.0", "v0.1.1")
	old := exe + ".old"

	if err := os.WriteFile(old, []byte(oldPhpv), 0o700); err != nil {
		t.Fatal(err)
	}

	platformtest.HoldOpen(t, old)

	args := []string{"self-update"}
	english := old + " is still in use by a phpv that an earlier update left running"
	hint := "Close that phpv, then run phpv self-update again"

	assertOutput(t, args, m.run(args...), failed(1, consoletest.ErrorBlock(english, hint)))
	assertOutput(t, args, m.in("es").run(args...), failed(1, consoletest.ErrorBlock(old+" sigue en uso por un phpv que una actualización anterior dejó en ejecución", "Cierra ese phpv y ejecuta phpv self-update de nuevo")))
	assertJSON(t, m, args, 1, errorJSON("phpv_in_use", english, hint))

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("phpv self-update with phpv.exe.old in use made the server get %v, want no request", requests)
	}

	if data, err := os.ReadFile(exe); err != nil || string(data) != oldPhpv {
		t.Errorf("phpv.exe holds %q, %v, want %q", data, err, oldPhpv)
	}

	if entries, err := os.ReadDir(filepath.Dir(exe)); err != nil || len(entries) != 2 {
		t.Errorf("the folder of phpv.exe holds %v, %v, want phpv.exe and phpv.exe.old alone", entries, err)
	}
}

func TestClean_AnOldPhpvInUseStaysAndOnlyTheVerboseRunSaysSo(t *testing.T) {
	t.Parallel()

	m, _, exe := releaseMachine(t, "v0.1.1", "v0.1.1")
	old := exe + ".old"

	if err := os.WriteFile(old, []byte(oldPhpv), 0o700); err != nil {
		t.Fatal(err)
	}

	platformtest.HoldOpen(t, old)

	quiet := m.run("list")
	if quiet.code != 0 || quiet.stderr != "" {
		t.Errorf("phpv list with phpv.exe.old in use = exit %d, stderr %q, want exit 0 and nothing on stderr", quiet.code, quiet.stderr)
	}

	loud := m.run("list", "--verbose")
	if loud.code != 0 || !strings.Contains(loud.stderr, "phpv.exe.old") || loud.stdout != quiet.stdout {
		t.Errorf("phpv list --verbose with phpv.exe.old in use = %+v, want exit 0, the same stdout as without it and a line about phpv.exe.old on stderr", loud)
	}

	if data, err := os.ReadFile(old); err != nil || string(data) != oldPhpv {
		t.Errorf("phpv.exe.old holds %q, %v, want it as it was", data, err)
	}
}
