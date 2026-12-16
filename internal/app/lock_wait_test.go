package app_test

import (
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestLock_AnotherPhpvThatKeepsItMakesAWritingCommandStopAfterTheWaitOfTheRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		args    []string
		machine func(t *testing.T) machine
	}{
		{"install", []string{"install", "8.5"}, func(t *testing.T) machine {
			t.Helper()

			m, _ := newMachine(t, nil).serve(t, fakeBuild(t, "8.5.13", ""))

			return m
		}},
		{"composer_install", []string{"composer", "install"}, func(t *testing.T) machine {
			t.Helper()

			m, _ := composerMachine(t)

			return m
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := tc.machine(t)
			m.lockWait = lockWait

			lock, err := home.New(m.root, home.Options{}).Lock(t.Context())
			if err != nil {
				t.Fatalf("take the lock as another phpv: %v", err)
			}

			t.Cleanup(func() { _ = lock.Release() })

			// A command that waits the 10 seconds of the home package finds
			// the lock free after the trap's delay and goes through, which
			// is the failure.
			disarm := platformtest.TrapLongWait(func() { _ = lock.Release() })
			got := m.run(tc.args...)

			disarm()

			want := consoletest.ErrorBlock("Another phpv holds the lock "+consoletest.Piece(filepath.Join(m.root, ".lock")),
				"Wait until it ends, then run the command again")
			assertOutput(t, tc.args, got, failed(1, want))
		})
	}
}
