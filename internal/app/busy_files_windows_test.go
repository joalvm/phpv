package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestUse_AnotherPhpvCopyingTheLauncherDoesNotStopTheCommand(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})

	// The copy that another phpv writes into bin before it renames it to
	// composer.exe, held open as that phpv holds it.
	copying := filepath.Join(m.root, "bin", ".tmp-composer.exe-K3LQ7A")
	if err := os.MkdirAll(filepath.Dir(copying), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(copying, []byte("being written"), 0o600); err != nil {
		t.Fatal(err)
	}

	platformtest.HoldOpen(t, copying)

	use := []string{"use", "8.5"}
	assertOutput(t, use, m.run(use...), printed(
		consoletest.Warning("No php is in the PATH.")+consoletest.Next("Run phpv setup, then open a new terminal")+
			consoletest.Done("PHP 8.5.13 is the active version.")+consoletest.Detail("It reaches every terminal, the IDE and Composer.")))

	if _, err := os.Stat(copying); err != nil {
		t.Errorf("stat the copy of the launcher after phpv use 8.5: %v, want it kept for the phpv that writes it", err)
	}
}

func TestIni_APhpIniThatStaysHeldFailsAfterTheBusyWaitOfTheRun(t *testing.T) {
	t.Parallel()

	m := extMachine(t)
	before := m.iniOf(t, "8.4")
	release := platformtest.HoldOpen(t, filepath.Join(m.version("8.4"), "php.ini"))

	// A run that waits the two seconds of production finds the php.ini
	// free after the trap's delay and replaces it, which is the failure. The
	// delay starts when PHP checks the php.ini of 8.5, the last of the
	// stages, which comes before the rename of the php.ini of 8.4.
	last := m.version("8.5")
	phpexectest.WatchRuns(t, last)

	disarm := platformtest.TrapLongWaitOnRun(last, filepath.Join(last, phpexectest.RunLog), release)
	got := m.run("ini", "set", "memory_limit", "512M")

	disarm()

	if got.code != 1 || !strings.Contains(got.stderr, "8.4") {
		t.Errorf("phpv ini set with the php.ini of 8.4 held open = exit %d, stderr %q, want exit 1 and a message that names 8.4", got.code, got.stderr)
	}

	if after := m.iniOf(t, "8.4"); after != before {
		t.Errorf("the php.ini of 8.4 after a rename that failed = %q, want it as it was: %q", after, before)
	}
}
