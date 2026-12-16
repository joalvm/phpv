package versions

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestInstallVCRuntime_OnlyTheInstallerOfTheRedistributableRuns(t *testing.T) {
	t.Parallel()

	ran := []string{"hold", "verify", "name", "run", "release"}
	refused := []string{"hold", "verify", "name", "release"}

	tests := []struct {
		name    string
		windows fakeWindows
		want    vcOutcome
		events  []string
		runs    int
	}{
		{name: "the_installer", want: vcInstalled, events: ran, runs: 1},
		{name: "any_case", windows: fakeWindows{original: "VC_REDIST.x64.exe"}, want: vcInstalled, events: ran, runs: 1},
		{name: "another_signed_program", windows: fakeWindows{original: "Cmd.Exe.MUI"}, want: vcNotTheRuntime, events: refused},
		{name: "the_x86_installer", windows: fakeWindows{original: "VC_redist.x86.exe"}, want: vcNotTheRuntime, events: refused},
		{name: "the_name_and_more", windows: fakeWindows{original: "VC_redist.x64.exe.mui"}, want: vcNotTheRuntime, events: refused},
		{name: "no_name", windows: fakeWindows{original: " "}, want: vcNotTheRuntime, events: refused},
		{name: "the_name_cannot_be_read", windows: fakeWindows{nameErr: errors.New("no version resource")}, want: vcNotTheRuntime, events: refused},
		{name: "unsigned_before_its_name", windows: fakeWindows{unsigned: true, original: "Cmd.Exe.MUI"}, want: vcBadSignature,
			events: []string{"hold", "verify", "release"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			base, asked := linkServer(t, "first", "second")
			w := &tc.windows
			opts := w.options("")
			opts.VCRuntimeURLs = []string{base + "/first/vc_redist.x64.exe", base + "/second/vc_redist.x64.exe"}

			got, _ := installRuntimeOf85(t, New(newFolder(t, nil), opts))
			if got.Outcome != tc.want {
				t.Errorf("installVCRuntime outcome = %q, want %q", got.Outcome, tc.want)
			}

			if diff := cmp.Diff(tc.events, w.events); diff != "" {
				t.Errorf("the calls on the installer (-want +got):\n%s", diff)
			}

			if asked("second") != 0 {
				t.Errorf("phpv asked for the second link %d times after the first gave a file, want none", asked("second"))
			}

			assertInstallerRuns(t, w, tc.runs)
		})
	}
}

func TestInstallVCRuntime_ReadsTheNameOfTheFileThatItChecked(t *testing.T) {
	t.Parallel()

	url, _ := installerServer(t)
	w := &fakeWindows{}

	got, _ := installRuntimeOf85(t, New(newFolder(t, nil), w.options(url)))

	if diff := cmp.Diff(w.verified, w.named); diff != "" || got.Outcome != vcInstalled {
		t.Errorf("installVCRuntime = %+v, read the names of the files (-checked +named):\n%s", got, diff)
	}
}
