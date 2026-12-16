package versions

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/platform"
)

// typed returns what the user types in a terminal.
func typed(text string) *string {
	return &text
}

// runtimeScene returns the setup of a golden test of phpv install 8.5, on a
// phpv folder where PHP 8.5 is installed, and on the Windows w, where a
// fake Microsoft sends the installer of the VC++ runtime.
func runtimeScene(w *fakeWindows, typed *string) func(*testing.T) scene {
	return func(t *testing.T) scene {
		t.Helper()

		h := newFolder(t, map[string]string{"8.5": "8.5.13"})
		activate(t, h, "8.5")
		writePhar(t, h, "a phar, so phpv offers no Composer")

		url, _ := installerServer(t)

		return scene{service: serviceOf(h, w.options(url)), typed: typed}
	}
}

func TestCommands_InstallOffersTheVCRuntimeAndSaysWhenWindowsMustRestart(t *testing.T) {
	t.Parallel()

	// Each look runs on its own Windows, which the installer changes.
	assertLooks(t, func(t *testing.T) scene {
		t.Helper()

		return runtimeScene(&fakeWindows{exitCode: 3010}, typed("\n"))(t)
	}, "install", "8.5")
}

func TestCommands_InstallOffersTheVCRuntimeThatWindowsLacks(t *testing.T) {
	t.Parallel()

	const (
		needs   = "WARNING PHP 8.5 needs the Visual C++ Redistributable 14.40 or newer, and Windows has"
		without = "WARNING PHP 8.5 does not start without the Visual C++ Redistributable."
	)

	tests := []struct {
		name    string
		windows fakeWindows
		typed   *string
		args    []string

		// line is a sentence that stdout holds, asked tells whether phpv
		// asked, and runs counts the runs of the installer.
		line  string
		asked bool
		runs  int
	}{
		{name: "no_terminal_asks_nothing", line: without},
		{name: "answer_no", typed: typed("n\n"), line: without, asked: true},
		{name: "end_of_input", typed: typed(""), line: without, asked: true},
		{name: "yes_flag_installs", args: []string{"--yes"}, line: "14.50 INSTALLED", runs: 1},
		{name: "enter_installs_with_a_restart_pending", windows: fakeWindows{exitCode: 3010}, typed: typed("\n"), asked: true, runs: 1,
			line: "WARNING Restart Windows to finish installing the Visual C++ Redistributable."},
		{name: "old_runtime_and_a_newer_one_present", windows: fakeWindows{installed: platform.LinkerVersion{Major: 14, Minor: 38}, exitCode: 1638},
			args: []string{"--yes"}, runs: 1, line: needs + " 14.38."},
		{name: "installer_fails", windows: fakeWindows{exitCode: 1}, args: []string{"--yes"}, runs: 1,
			line: "WARNING phpv could not install the Visual C++ Redistributable."},
		{name: "bad_signature", windows: fakeWindows{unsigned: true}, args: []string{"--yes"},
			line: "WARNING The installer of the Visual C++ Redistributable is not signed by Microsoft Corporation, so phpv deleted it without running it."},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			w := &tc.windows
			m := runtimeScene(w, tc.typed)(t)

			got := runInTerminal(t, i18n.English, tc.typed, m.service, append([]string{"install", "8.5"}, tc.args...)...)
			if line := collapsed(got.stdout); got.code != 0 || !strings.Contains(line, tc.line) {
				t.Errorf("phpv install 8.5 %q = %+v, want exit 0 and the sentence %q on stdout", tc.args, got, tc.line)
			}

			if asked := strings.Contains(got.stderr, "[yes/no]"); asked != tc.asked || len(w.runs) != tc.runs {
				t.Errorf("phpv install 8.5 %q asked %v and ran the installer %d times, want %v and %d", tc.args, asked, len(w.runs), tc.asked, tc.runs)
			}
		})
	}
}

func TestCommands_VCRuntimeIsAFieldOfTheJSONResult(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want map[string]any
	}{
		{
			name: "no_answer_is_no",
			args: []string{"install", "8.5", "--json"},
			want: map[string]any{"needed": "14.40", "installed": "", "enough": false, "outcome": "refused"},
		},
		{
			name: "yes_installs",
			args: []string{"install", "8.5", "--json", "--yes"},
			want: map[string]any{"needed": "14.40", "installed": "14.50", "enough": true, "outcome": "installed"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, map[string]string{"8.5": "8.5.13"})
			activate(t, h, "8.5")
			writePhar(t, h, "a phar, so phpv offers no Composer")

			url, _ := installerServer(t)
			w := &fakeWindows{}

			got := runInTerminal(t, i18n.English, typed("n\n"), serviceOf(h, w.options(url)), tc.args...)

			document, ok := decodeJSON(t, got).(map[string]any)
			if !ok || got.code != 0 || got.stderr != "" {
				t.Fatalf("phpv %q = %+v, want one JSON object and nothing on stderr", tc.args, got)
			}

			if diff := cmp.Diff(tc.want, document["vc_runtime"]); diff != "" {
				t.Errorf("phpv %q vc_runtime (-want +got):\n%s", tc.args, diff)
			}
		})
	}
}
