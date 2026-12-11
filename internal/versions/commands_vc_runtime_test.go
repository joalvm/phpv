package versions

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/platform"
)

// typed returns what the user types in a terminal.
func typed(text string) *string {
	return &text
}

func TestCommands_InstallOffersTheVCRuntimeThatWindowsLacks(t *testing.T) {
	t.Parallel()

	const (
		missing  = "PHP 8.5 needs the Visual C++ Redistributable 14.40 or newer, and Windows has none.\n"
		old      = "PHP 8.5 needs the Visual C++ Redistributable 14.40 or newer, and Windows has 14.38.\n"
		question = "Install the latest Visual C++ Redistributable from Microsoft now? Windows asks for administrator rights. [Y/n] "
	)

	downloading := func(url string) string { return "Downloading " + url + ".\n" }
	warning := func(url string) string {
		return "PHP 8.5 does not start without the Visual C++ Redistributable. Install it from " + url + ".\n"
	}

	tests := []struct {
		name    string
		windows fakeWindows
		typed   *string
		yes     bool
		stderr  func(url string) string
		runs    int
	}{
		{name: "no_terminal_asks_nothing", stderr: func(url string) string { return missing + warning(url) }},
		{name: "answer_no", typed: typed("n\n"), stderr: func(url string) string { return missing + question + warning(url) }},
		{name: "end_of_input", typed: typed(""), stderr: func(url string) string { return missing + question + warning(url) }},
		{name: "yes_installs", yes: true, runs: 1, stderr: func(url string) string {
			return missing + downloading(url) + "Installed the Visual C++ Redistributable.\n"
		}},
		{name: "enter_installs_with_a_restart_pending", windows: fakeWindows{exitCode: 3010}, typed: typed("\n"), runs: 1, stderr: func(url string) string {
			return missing + question + downloading(url) + "Installed the Visual C++ Redistributable. Restart Windows to finish.\n"
		}},
		{name: "old_runtime_and_a_newer_one_present", windows: fakeWindows{installed: platform.LinkerVersion{Major: 14, Minor: 38}, exitCode: 1638},
			yes: true, runs: 1, stderr: func(url string) string {
				return old + downloading(url) + "Windows already has a newer Visual C++ Redistributable.\n"
			}},
		{name: "installer_fails", windows: fakeWindows{exitCode: 1}, yes: true, runs: 1, stderr: func(url string) string {
			return missing + downloading(url) + "phpv could not install the Visual C++ Redistributable.\n" + warning(url)
		}},
		{name: "bad_signature", windows: fakeWindows{unsigned: true}, yes: true, stderr: func(url string) string {
			return missing + downloading(url) +
				"The installer of the Visual C++ Redistributable is not signed by Microsoft Corporation, so phpv deleted it without running it.\n" +
				warning(url)
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, map[string]string{"8.5": "8.5.13"})
			activate(t, h, "8.5")
			writePhar(t, h, "a phar, so phpv offers no Composer")

			url, _ := installerServer(t)
			w := &tc.windows

			args := []string{"install", "8.5"}
			if tc.yes {
				args = append(args, "--yes")
			}

			got := runInTerminal(t, i18n.English, tc.typed, serviceOf(h, w.options(url)), args...)
			want := commandRun{
				stdout: "PHP 8.5.13 is already installed. Run phpv update 8.5 to get its latest patch.\n",
				stderr: tc.stderr(url),
			}

			if got != want {
				t.Errorf("phpv %q = %+v, want %+v", args, got, want)
			}

			if len(w.runs) != tc.runs {
				t.Errorf("phpv %q ran the installer %d times, want %d", args, len(w.runs), tc.runs)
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

func TestCommands_UpdateOffersTheRuntimeOfTheVersionThatNeedsItMost(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	activate(t, h, "8.5")

	server := phpbuildtest.NewServer(t, latestBuilds(t)...)
	url, sent := installerServer(t)
	w := &fakeWindows{
		installed: platform.LinkerVersion{Major: 14, Minor: 44},
		needs: map[string]platform.LinkerVersion{
			"8.4": {Major: 14, Minor: 40},
			"8.5": {Major: 14, Minor: 50},
		},
	}

	opts := w.options(url)
	opts.DownloadsURL = server.URL

	got := runCommand(t, "es", serviceOf(h, opts), "update")
	want := commandRun{
		stdout: "PHP 8.4 está al día: 8.4.16.\nPHP 8.5 está al día: 8.5.13.\n",
		stderr: "PHP 8.5 necesita el Visual C++ Redistributable 14.50 o posterior, y Windows tiene el 14.44.\n" +
			"PHP 8.5 no arranca sin el Visual C++ Redistributable. Instálalo desde " + url + ".\n",
	}

	if got != want || sent.Load() != 0 {
		t.Errorf("phpv update in Spanish with an old runtime = %+v, %d installers sent, want %+v and none", got, sent.Load(), want)
	}
}
