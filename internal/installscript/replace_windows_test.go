package installscript

import (
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// older is the phpv.exe that the replace tests start from, when no program
// runs it.
const older = "the older phpv"

func TestInstall_ANewFileThatWindowsHoldsForAMomentIsMovedAgain(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.installPhpv(t, []byte(older))

		// A virus scanner reads the new file for a moment: three moves fail,
		// with the old phpv.exe already set aside.
		out := s.runWithMoveFaults(t, moves{aside: 3})

		assertInstalled(t, out)

		if diff := cmp.Diff(times("ASIDE", 3), injected(t, out)); diff != "" {
			t.Errorf("moves that failed (-want +got):\n%s", diff)
		}

		// No program runs the old phpv.exe, so the script deletes it once
		// the new one is in place: nothing is left beside it.
		want := map[string]string{
			"bin/phpv.exe": phpvOf(t, "amd64"),
			"php.toml":     "memory_limit = '1G'\n",
		}
		if diff := cmp.Diff(want, s.files(t)); diff != "" {
			t.Errorf("files of the phpv folder (-want +got):\n%s", diff)
		}

		s.assertClean(t)
	})
}

func TestInstall_AFirstInstallMovesANewFileThatWindowsHoldsForAMomentAgain(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))

		out := s.runWithMoveFaults(t, moves{fresh: 3})

		assertInstalled(t, out)

		want := map[string]string{"bin/phpv.exe": phpvOf(t, "amd64")}
		if diff := cmp.Diff(want, s.files(t)); diff != "" {
			t.Errorf("files of the phpv folder (-want +got):\n%s", diff)
		}
	})
}

func TestInstall_APhpvThatRunsIsSetAsideAndTheSetAsideMoveIsTriedAgain(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.installPhpv(t, standIn(t))
		keepRunning(t, s.phpv())

		out := s.runWithMoveFaults(t, moves{target: 2})

		assertInstalled(t, out)

		if diff := cmp.Diff(times("TARGET", 2), injected(t, out)); diff != "" {
			t.Errorf("moves that failed (-want +got):\n%s", diff)
		}

		want := map[string]string{
			"bin/phpv.exe":     phpvOf(t, "amd64"),
			"bin/phpv.exe.old": string(standIn(t)),
			"php.toml":         "memory_limit = '1G'\n",
		}
		if diff := cmp.Diff(want, s.files(t)); diff != "" {
			t.Errorf("files of the phpv folder (-want +got):\n%s", diff)
		}
	})
}

func TestInstall_ANewFileThatCannotTakeItsPlaceLeavesTheOldPhpvWhereItWas(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.installPhpv(t, standIn(t))
		keepRunning(t, s.phpv())

		before := s.files(t)

		// The running phpv.exe is set aside, since Windows allows that, and
		// then every move of the new file fails, as it does while a virus
		// scanner holds it.
		out := s.runWithMoveFaults(t, moves{aside: 999})

		assertFailed(t, out, "being used by another process")

		if diff := cmp.Diff(before, s.files(t)); diff != "" {
			t.Errorf("files of the phpv folder (-before +after):\n%s", diff)
		}

		s.assertClean(t)
	})
}

func TestInstall_AnOldPhpvThatCannotBePutBackIsPutBackAfterAnotherTry(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.installPhpv(t, standIn(t))
		keepRunning(t, s.phpv())

		before := s.files(t)

		out := s.runWithMoveFaults(t, moves{aside: 999, old: 2})

		assertFailed(t, out, "being used by another process")

		if diff := cmp.Diff(before, s.files(t)); diff != "" {
			t.Errorf("files of the phpv folder (-before +after):\n%s", diff)
		}
	})
}

func TestInstall_AnOldPhpvThatStaysOutOfPlaceIsNamedInTheError(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.installPhpv(t, standIn(t))
		keepRunning(t, s.phpv())

		out := s.runWithMoveFaults(t, moves{aside: 999, old: 999})

		assertFailed(t, out, "could not be put back", "phpv.exe.old", "Rename it to phpv.exe")

		if _, err := os.Stat(s.phpv()); err == nil {
			t.Errorf("%s exists, want the old phpv.exe only at phpv.exe.old, the case the error describes", s.phpv())
		}

		if data, err := os.ReadFile(s.phpv() + ".old"); err != nil || string(data) != string(standIn(t)) {
			t.Errorf("phpv.exe.old holds %q, %v, want the old phpv.exe", data, err)
		}
	})
}
