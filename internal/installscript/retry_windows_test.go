package installscript

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

// sleepRecorder replaces Start-Sleep with a function that waits no time and
// records the milliseconds it was asked for, so a test sees how long the
// script waits without waiting.
const sleepRecorder = `$global:Slept = @(); function Start-Sleep { param([int]$Milliseconds); $global:Slept += $Milliseconds }; `

// sleptLine is the line that tells the waits that sleepRecorder recorded.
const sleptLine = `'SLEPT=' + ($global:Slept -join ','); `

// runRecordingWaits runs the script with the moves of m made to fail, and
// returns what the shell printed and the milliseconds the script waited
// between two tries, in order.
func (s *scenario) runRecordingWaits(t *testing.T, m moves) (output string, waits []string) {
	t.Helper()

	s.setMoveFaults(m)

	output, _ = s.command(t, moveFaults+sleepRecorder+wrapperBody+injectedLine+sleptLine+`exit 0`)

	return output, listed(t, output, "SLEPT=")
}

func TestInstall_RetryMillisecondsSetTheWaitBetweenTwoTriesOfAMove(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
		unset bool
		want  string
	}{
		{name: "a few milliseconds", value: "7", want: "7"},
		{name: "zero", value: "0", want: "0"},
		{name: "empty", value: "", want: "150"},
		{name: "not set", unset: true, want: "150"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			eachShell(t, func(t *testing.T, sh shell) {
				t.Helper()

				s := newScenario(t, sh, zipsOf(t, "amd64"))

				if tc.unset {
					delete(s.env, "PHPV_INSTALL_RETRY_MS")
				} else {
					s.env["PHPV_INSTALL_RETRY_MS"] = tc.value
				}

				// Three moves of the new file fail, as they do while a virus
				// scanner reads it.
				out, waits := s.runRecordingWaits(t, moves{fresh: 3})

				assertInstalled(t, out)

				if diff := cmp.Diff(times(tc.want, 3), waits); diff != "" {
					t.Errorf("milliseconds the script waited (-want +got):\n%s", diff)
				}
			})
		})
	}
}

func TestInstall_AMoveIsTriedTenTimes(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))

		out, waits := s.runRecordingWaits(t, moves{fresh: 999})

		assertFailed(t, out, "being used by another process")

		if diff := cmp.Diff(times("FRESH", 10), injected(t, out)); diff != "" {
			t.Errorf("moves that failed (-want +got):\n%s", diff)
		}

		if diff := cmp.Diff(times("5", 9), waits); diff != "" {
			t.Errorf("milliseconds the script waited (-want +got):\n%s", diff)
		}
	})
}

func TestInstall_ARetryValueThatIsNoWholeNumberStopsTheScriptBeforeItDownloads(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"abc", "-1", "1.5", "99999999999"} {
		t.Run(value, func(t *testing.T) {
			eachShell(t, func(t *testing.T, sh shell) {
				t.Helper()

				s := newScenario(t, sh, zipsOf(t, "amd64"))
				s.installPhpv(t, []byte(older))
				s.env["PHPV_INSTALL_RETRY_MS"] = value
				before := s.files(t)

				assertFailed(t, s.run(t), "PHPV_INSTALL_RETRY_MS", value)
				assertRequests(t, s.server, nil)

				if diff := cmp.Diff(before, s.files(t)); diff != "" {
					t.Errorf("files of the phpv folder (-before +after):\n%s", diff)
				}

				s.assertClean(t)
			})
		})
	}
}
