package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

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
			disarm := platformtest.TrapLongWaitOnTemp(filepath.Dir(launcher), holdOpen(t, launcher))
			got := m.in(lang).run("self-update")

			disarm()

			if got.code != 0 || got.stderr != "" {
				t.Errorf("phpv self-update with the launcher in use = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
			}

			assertGolden(t, got.stdout)
			assertLauncherState(t, m, "the old launcher", "v0.1.0")

			if data, err := os.ReadFile(exe); err != nil || string(data) != newPhpv {
				t.Errorf("phpv.exe holds %q, %v, want the new phpv: the update is done", data, err)
			}
		})
	}
}

func TestSelfUpdate_ALauncherInUseIsNoCopyInTheDocumentAndTheVerboseRunSaysWhy(t *testing.T) {
	t.Parallel()

	m, _, _ := releaseMachine(t, "v0.1.0", "v0.1.1")
	launcher := withLauncher(t, m, "v0.1.0")
	disarm := platformtest.TrapLongWaitOnTemp(filepath.Dir(launcher), holdOpen(t, launcher))
	got := m.run("self-update", "--json", "--verbose")

	disarm()

	if got.code != 0 || !strings.Contains(got.stderr, "could not copy the new phpv as the Composer launcher") || !strings.Contains(got.stderr, launcher) {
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

	holdOpen(t, old)

	args := []string{"self-update"}
	english := old + " is still in use by a phpv that an earlier update left running"
	hint := "Close that phpv, then run phpv self-update again"

	assertOutput(t, args, m.run(args...), failed(1, "phpv: "+english+". "+hint+".\n"))
	assertOutput(t, args, m.in("es").run(args...), failed(1, "phpv: "+old+
		" sigue en uso por un phpv que una actualización anterior dejó en ejecución. Cierra ese phpv y ejecuta phpv self-update de nuevo.\n"))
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

	holdOpen(t, old)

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
