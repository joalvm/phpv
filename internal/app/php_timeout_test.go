package app_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// hangingMachine returns a machine with PHP 8.5 installed from a fake
// build whose php.exe never ends, and a wait of 300 milliseconds for the
// PHP that a command starts for itself.
func hangingMachine(t *testing.T) machine {
	t.Helper()

	m, _ := newMachine(t, nil).serve(t, extBuild(t, "8.5.13"))
	m.succeed(t, "install", "8.5")

	phpexectest.Hang(t, m.version("8.5"))

	m.phpWait = 300 * time.Millisecond

	return m
}

// hangingExe is the php.exe of 8.5 in the machine of hangingMachine.
func hangingExe(m machine) string {
	return filepath.Join(m.version("8.5"), "php.exe")
}

func TestExt_APHPThatNeverEndsStopsTheCommandAndChangesNothing(t *testing.T) {
	t.Parallel()

	m := hangingMachine(t)
	layer := m.layerText(t, "")
	ini := m.iniOf(t, "8.5")

	message := hangingExe(m) + " did not end within 0.3 seconds"
	hint := "Turn off what holds PHP, like a debugger that starts with every request, then run the command again"

	enable := []string{"ext", "enable", "gd"}
	assertOutput(t, enable, m.run(enable...), failed(1, consoletest.ErrorBlock(consoletest.Piece(hangingExe(m))+" did not end within 0.3 seconds", hint)))
	assertJSON(t, m, enable, 1, errorJSON("php_timeout", message, hint))

	if after := m.layerText(t, ""); after != layer {
		t.Errorf("the global layer after a command that stopped = %q, want it as it was: %q", after, layer)
	}

	if after := m.iniOf(t, "8.5"); after != ini {
		t.Errorf("the php.ini of 8.5 after a command that stopped = %q, want it as it was: %q", after, ini)
	}

	lock, err := home.New(m.root, home.Options{}).Lock(t.Context())
	if err != nil {
		t.Fatalf("take the lock of the phpv folder after a command that stopped: %v, want it free", err)
	}

	if err := lock.Release(); err != nil {
		t.Error(err)
	}
}

func TestExt_APHPThatNeverEndsIsReportedInSpanishToo(t *testing.T) {
	t.Parallel()

	m := hangingMachine(t)

	want := consoletest.ErrorBlock(consoletest.Piece(hangingExe(m))+" no terminó en 0.3 segundos", "Desactiva lo que retiene PHP, como un depurador que se inicia con cada solicitud, y vuelve a ejecutar el comando")

	enable := []string{"ext", "enable", "gd"}
	assertOutput(t, enable, m.in("es").run(enable...), failed(1, want))
}

func TestComposerUpdate_APHPThatNeverEndsStopsTheCommandAfterTheWait(t *testing.T) {
	t.Parallel()

	m, _ := updateMachine(t, versionPhar("2.10.1")...)
	phpexectest.Hang(t, m.version("8.5"))

	m.phpWait = 300 * time.Millisecond

	update := []string{"composer", "update"}
	assertOutput(t, update, m.run(update...), failed(1, consoletest.ErrorBlock(consoletest.Piece(activeExe(t, m))+" did not end within 0.3 seconds", "Turn off what holds PHP, like a debugger that starts with every request, then run the command again")))
}

func TestUpdate_APHPThatNeverEndsLeavesComposerAsItWasAfterTheWait(t *testing.T) {
	t.Parallel()

	m := hangingMachine(t)
	linkActivePHP(t, m)

	m.composerURL = composertest.NewServer(t, composertest.Release{Version: "2.11.4"}).URL
	writePharOf(t, m, scriptOf(versionPhar("2.10.1")...))

	update := []string{"update"}
	got := m.run(update...)
	assertShows(t, update, got, 0,
		"PHP 8.5 8.5.13 UP TO DATE", "WARNING "+activeExe(t, m)+" did not end within 0.3 seconds.", "→ Try again with phpv composer update")

	if got.stderr != "" || strings.Contains(got.stdout, "DONE") {
		t.Errorf("phpv update with a PHP that never ends = %+v, want the warning on stdout, nothing on stderr and no DONE: nothing was installed", got)
	}
}

// activeExe is the PHP of the active version of m that phpv starts for
// Composer: php.exe on Windows, and php on every other system.
func activeExe(t *testing.T, m machine) string {
	t.Helper()

	return filepath.Join(m.current(), filepath.Base(phpexectest.Build(t)))
}

// linkActivePHP puts the fake PHP where phpv looks for the PHP of Composer,
// unless the build of the active version of m holds it already, as on
// Windows.
func linkActivePHP(t *testing.T, m machine) {
	t.Helper()

	if err := os.Link(phpexectest.Build(t), activeExe(t, m)); err != nil && !errors.Is(err, fs.ErrExist) {
		t.Fatalf("link the fake PHP as the PHP of Composer: %v", err)
	}
}
