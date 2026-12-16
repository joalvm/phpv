package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// handEdit rewrites the php.ini of minor as a php.ini that phpv generated
// and someone edited: it holds a phpv-hash line that its content does not
// match.
func (p powerShell) handEdit(t *testing.T, minor string) {
	t.Helper()

	text := "; phpv-hash: " + strings.Repeat("0", 64) + "\n; edited by hand\nmemory_limit = 1G\n"
	if err := os.WriteFile(filepath.Join(p.version(minor), "php.ini"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSetup_AHandEditedPHPIniStopsTheMigrationAndHintsAtIniImportInsteadOfForce(t *testing.T) {
	t.Parallel()

	for _, lang := range []string{"en", "es"} {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()

			m := powerShellMachine(t)
			m.machine = m.in(lang)
			m.handEdit(t, "8.5")

			got := m.run("setup")
			if got.code != 1 || got.stdout != "" {
				t.Fatalf("phpv setup = exit %d, stdout %q, want exit 1 and nothing on stdout", got.code, got.stdout)
			}

			if strings.Contains(got.stderr, "--force") {
				t.Errorf("phpv setup stderr = %q, want no hint that names --force, a flag phpv setup lacks", got.stderr)
			}

			assertGolden(t, got.stderr)
		})
	}
}

func TestSetup_APHPThatNeverEndsStopsTheMigrationAfterTheWait(t *testing.T) {
	t.Parallel()

	m := powerShellMachine(t)
	phpexectest.Hang(t, m.version("8.4"))

	m.phpWait = 300 * time.Millisecond

	setup := []string{"setup"}
	assertOutput(t, setup, m.run(setup...), failed(1, consoletest.ErrorBlock(consoletest.Piece(filepath.Join(m.version("8.4"), "php.exe"))+" did not end within 0.3 seconds", "Turn off what holds PHP, like a debugger that starts with every request, then run the command again")))
}
