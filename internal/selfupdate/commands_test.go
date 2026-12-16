package selfupdate

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/i18n"
)

// commandRun is what one run of phpv self-update printed and exited with.
type commandRun struct {
	stdout string
	stderr string
	code   int
}

// runCommand runs phpv self-update the way app runs it: under the phpv root
// command, with the console in the mode that --json chooses, and every
// error reported through ErrorTable. app adds the tables of the other
// features around it, which map a download whose sum does not match.
func runCommand(t *testing.T, lang i18n.Lang, service func() (*Service, error), args ...string) commandRun {
	t.Helper()

	translator, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer

	out := console.New(console.Options{
		Stdout:     &stdout,
		Stderr:     &stderr,
		Stdin:      strings.NewReader(""),
		Translator: translator,
		JSON:       slices.Contains(args, "--json"),
		Verbose:    slices.Contains(args, "--verbose"),
	})

	root := &cobra.Command{Use: "phpv", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("verbose", false, "")
	root.AddCommand(Commands(translator, out, service)...)
	root.SetOut(&stdout)
	root.SetArgs(args)

	code := out.Report(root.Execute(), ErrorTable())

	return commandRun{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

func TestCommands_AnArgumentIsABadUsage(t *testing.T) {
	t.Parallel()

	service := func() (*Service, error) { return nil, errors.New("must not build the service") }

	got := runCommand(t, i18n.English, service, "self-update", "v0.1.1")
	if got.code != 2 || got.stdout != "" || !strings.HasPrefix(got.stderr, "\n  ERROR  ") {
		t.Errorf("phpv self-update v0.1.1 = %+v, want exit 2, nothing on stdout and a message on stderr", got)
	}
}

func TestCommands_AServiceThatCannotBeBuiltIsAnUnexpectedError(t *testing.T) {
	t.Parallel()

	service := func() (*Service, error) { return nil, errors.New("no service") }

	got := runCommand(t, i18n.English, service, "self-update", "--json")
	if got.code != 1 || got.stderr != "" || !strings.Contains(got.stdout, `"code": "unexpected"`) {
		t.Errorf("phpv self-update --json without a service = %+v, want exit 1 and the error unexpected", got)
	}
}

func TestCommands_AServiceWithoutTheURLOfTheReleasesIsAnUnexpectedErrorThatMakesNoRequest(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.1.0", "v0.1.1")
	u.opts.ReleasesURL = ""
	service := func() (*Service, error) { return New(testClient(), u.opts), nil }

	got := runCommand(t, i18n.English, service, "self-update", "--json")
	if got.code != 1 || got.stderr != "" || !strings.Contains(got.stdout, `"code": "unexpected"`) {
		t.Errorf("phpv self-update --json without releases = %+v, want exit 1 and the error unexpected", got)
	}

	if requests := u.server.Requests(); len(requests) != 0 {
		t.Errorf("phpv self-update without releases made the server get %v, want no request", requests)
	}
}

func TestErrorTable_MapsEachErrorToItsCodeAndTexts(t *testing.T) {
	t.Parallel()

	status := &download.StatusError{URL: "https://example.test/checksums.txt", Code: 500}

	tests := []struct {
		name string
		err  error
		code string
		want string
	}{
		{
			name: "not_a_release", err: &notAReleaseError{version: "(devel)"}, code: "not_a_release",
			want: consoletest.ErrorBlock("This phpv is (devel), which is not a release, so it cannot tell which release is newer", "Install phpv with the install script or with Scoop, then run phpv self-update"),
		},
		{
			name: "no_release_build", err: &noReleaseBuildError{arch: "arm64"}, code: "no_release_build",
			want: consoletest.ErrorBlock("The latest release of phpv has no phpv.exe for arm64", "Try again later, or report the release in the repository of phpv"),
		},
		{
			name: "phpv_in_use", err: &inUseError{path: `C:\phpv\phpv.exe.old`, err: errors.New("access denied")}, code: "phpv_in_use",
			want: consoletest.ErrorBlock(`C:\phpv\phpv.exe.old is still in use by a phpv that an earlier update left running`, "Close that phpv, then run phpv self-update again"),
		},
		{
			name: "download_failed", err: &downloadError{url: status.URL, err: status}, code: "download_failed",
			want: consoletest.ErrorBlock("Could not download https://example.test/checksums.txt", "Check the internet connection, and the proxy in HTTPS_PROXY, then try again"),
		},
		{
			name: "a_wrapped_error", err: fmt.Errorf("update: %w", &noReleaseBuildError{arch: "arm64"}), code: "no_release_build",
			want: consoletest.ErrorBlock("The latest release of phpv has no phpv.exe for arm64", "Try again later, or report the release in the repository of phpv"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			service := func() (*Service, error) { return nil, tc.err }

			got := runCommand(t, i18n.English, service, "self-update")
			if got != (commandRun{stderr: tc.want, code: 1}) {
				t.Errorf("phpv self-update that fails with %v = %+v, want exit 1 and %q on stderr", tc.err, got, tc.want)
			}

			if json := runCommand(t, i18n.English, service, "self-update", "--json"); !strings.Contains(json.stdout, `"code": "`+tc.code+`"`) {
				t.Errorf("phpv self-update --json that fails with %v printed %q, want the code %s", tc.err, json.stdout, tc.code)
			}
		})
	}
}

func TestCommands_TheSecondLineSaysTheNextCommandCopiesTheLauncher(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		lang   i18n.Lang
		result Result
		want   string
	}{
		{
			name: "updated", lang: i18n.English, result: Result{Current: "v0.1.0", Latest: ptr("v0.1.1"), Updated: true},
			want: "phpv updated from v0.1.0 to v0.1.1",
		},
		{
			name: "updated_and_launcher_later", lang: i18n.English,
			result: Result{Current: "v0.1.0", Latest: ptr("v0.1.1"), Updated: true, launcherLater: true},
			want:   "phpv updated from v0.1.0 to v0.1.1\nComposer keeps the launcher in use. The next phpv command copies it.",
		},
		{
			name: "updated_and_launcher_later_in_spanish", lang: i18n.Lang("es"),
			result: Result{Current: "v0.1.0", Latest: ptr("v0.1.1"), Updated: true, launcherLater: true},
			want:   "phpv se actualizó de v0.1.0 a v0.1.1\nComposer mantiene en uso el lanzador. El siguiente comando de phpv lo copia.",
		},
		{
			// The second line belongs to an update: a run that updated nothing
			// has no launcher to copy.
			name: "newest_with_no_second_line", lang: i18n.English,
			result: Result{Current: "v0.1.1", Latest: ptr("v0.1.1"), launcherLater: true},
			want:   "phpv v0.1.1 is the newest release",
		},
		{
			// A phpv newer than the latest release names its own version.
			name: "newer_than_the_latest_release", lang: i18n.English,
			result: Result{Current: "v0.2.0", Latest: ptr("v0.1.9")},
			want:   "phpv v0.2.0 is the newest release",
		},
		{
			name: "scoop", lang: i18n.English, result: Result{Scoop: true, Current: "v0.1.0"},
			want: "phpv was installed with Scoop. Update it with: scoop update phpv",
		},
		{
			name: "winget", lang: i18n.English, result: Result{WinGet: true, Current: "v0.1.0", wingetPackage: "joalvm.phpv"},
			want: "phpv was installed with WinGet. Update it with: winget upgrade --id joalvm.phpv",
		},
		{
			name: "winget_in_spanish", lang: i18n.Lang("es"), result: Result{WinGet: true, Current: "v0.1.0", wingetPackage: "joalvm.phpv"},
			want: "phpv se instaló con WinGet. Actualízalo con: winget upgrade --id joalvm.phpv",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			translator, err := i18n.New(tc.lang)
			if err != nil {
				t.Fatal(err)
			}

			if got := (commands{texts: translator}).text(tc.result); got != tc.want {
				t.Errorf("text of %+v = %q, want %q", tc.result, got, tc.want)
			}
		})
	}
}
