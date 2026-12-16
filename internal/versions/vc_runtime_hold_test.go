package versions

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestInstallVCRuntime_HoldsTheInstallerFromBeforeTheCheckUntilTheRunEnds(t *testing.T) {
	t.Parallel()

	ran := []string{"hold", "verify", "name", "run", "release"}
	refused := []string{"hold", "verify", "release"}
	handle := errors.New("the handle is not valid")

	tests := []struct {
		name    string
		windows fakeWindows
		want    vcOutcome
		events  []string
		runs    int
	}{
		{name: "installed", want: vcInstalled, events: ran, runs: 1},
		{name: "installer_fails", windows: fakeWindows{exitCode: 1}, want: vcFailed, events: ran, runs: 1},
		{name: "uac_prompt_refused", windows: fakeWindows{runErr: errors.New("the user refused the UAC prompt")}, want: vcFailed, events: ran, runs: 1},
		{name: "bad_signature", windows: fakeWindows{unsigned: true}, want: vcBadSignature, events: refused},
		{name: "release_fails_after_a_run", windows: fakeWindows{releaseErr: handle}, want: vcInstalled, events: ran, runs: 1},
		{name: "release_fails_after_a_refusal", windows: fakeWindows{unsigned: true, releaseErr: handle}, want: vcBadSignature, events: refused},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			url, _ := installerServer(t)
			w := &tc.windows

			got, _ := installRuntimeOf85(t, New(newFolder(t, nil), w.options(url)))

			if got.Outcome != tc.want {
				t.Errorf("installVCRuntime outcome = %q, want %q", got.Outcome, tc.want)
			}

			// The release names a file that was still there: the folder of the
			// installer is deleted after it.
			if diff := cmp.Diff(tc.events, w.events); diff != "" {
				t.Errorf("the calls on the installer (-want +got):\n%s", diff)
			}

			assertInstallerRuns(t, w, tc.runs)
		})
	}
}

func TestInstallVCRuntime_AnInstallerThatCannotBeHeldIsNeitherCheckedNorRun(t *testing.T) {
	t.Parallel()

	url, _ := installerServer(t)
	w := &fakeWindows{holdErr: errors.New("another program is writing the installer")}

	got, _ := installRuntimeOf85(t, New(newFolder(t, nil), w.options(url)))

	if got.Outcome != vcFailed || len(w.verified) != 0 || len(w.runs) != 0 {
		t.Errorf("installVCRuntime of an installer that cannot be held = %+v, checked %q, ran %q; want failed and no check and no run",
			got, w.verified, w.runs)
	}

	assertInstallerRuns(t, w, 0)
}
