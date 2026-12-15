package versions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpini"
)

// commandRun is one run of a version command.
type commandRun struct {
	stdout string
	stderr string
	code   int
}

// runCommand runs a version command the way app runs it: under the phpv
// root command, with the console in the mode that --json and --yes
// choose, stdin no terminal, and every error reported through ErrorTable
// and then phpini.ErrorTable, as app does.
func runCommand(t *testing.T, lang i18n.Lang, service func() (*Service, error), args ...string) commandRun {
	t.Helper()

	return runInTerminal(t, lang, nil, service, args...)
}

// runInTerminal is runCommand with stdin a terminal where the user types
// typed, or no terminal when typed is nil.
func runInTerminal(t *testing.T, lang i18n.Lang, typed *string, service func() (*Service, error), args ...string) commandRun {
	t.Helper()

	translator, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer

	opts := console.Options{
		Stdout:     &stdout,
		Stderr:     &stderr,
		Stdin:      strings.NewReader(""),
		Yes:        slices.Contains(args, "--yes"),
		Translator: translator,
		JSON:       slices.Contains(args, "--json"),
	}

	if typed != nil {
		opts.Stdin = strings.NewReader(*typed)
		opts.StdinIsTerminal = true
	}

	out := console.New(opts)

	root := &cobra.Command{Use: "phpv", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("yes", false, "")
	table := slices.Concat(ErrorTable(), phpini.ErrorTable(), composer.ErrorTable())

	root.AddCommand(Commands(translator, out, service, table)...)
	root.SetArgs(args)

	code := out.Report(root.Execute(), table)

	return commandRun{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

// unreachable is the getcomposer.org of a test that has none: nothing
// listens there, so a test that reaches it fails instead of the network.
const unreachable = "http://127.0.0.1:1"

// serviceOf returns what builds the Service of h when a command runs, as
// app hands it to Commands. Without a Composer in opts, it gets one that
// has no getcomposer.org.
func serviceOf(h home.Home, opts Options) func() (*Service, error) {
	if opts.Composer == nil {
		opts.Composer = composer.New(h, opts.Client, unreachable)
	}

	return func() (*Service, error) {
		return New(h, opts), nil
	}
}

// decodeJSON decodes the one JSON document of a run.
func decodeJSON(t *testing.T, got commandRun) any {
	t.Helper()

	var document any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("decode %q: %v", got.stdout, err)
	}

	return document
}

// assertRun fails unless a run exited 0 with want on stdout and nothing
// on stderr.
func assertRun(t *testing.T, got commandRun, want string) {
	t.Helper()

	if got.code != 0 || got.stderr != "" || got.stdout != want {
		t.Errorf("run = exit %d, stdout %q, stderr %q, want exit 0 and stdout %q", got.code, got.stdout, got.stderr, want)
	}
}

func TestCommands_ListPrintsOneAlignedLinePerVersion(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13", "10.0": ""})
	activate(t, h, "8.5")
	service := serviceOf(h, Options{ProductVersion: readPatch})

	assertRun(t, runCommand(t, "es", service, "list"), "  8.4   8.4.16\n* 8.5   8.5.13\n  10.0\n")

	want := map[string]any{"versions": []any{
		map[string]any{"minor": "8.4", "patch": "8.4.16", "active": false},
		map[string]any{"minor": "8.5", "patch": "8.5.13", "active": true},
		map[string]any{"minor": "10.0", "patch": "", "active": false},
	}}
	if diff := cmp.Diff(want, decodeJSON(t, runCommand(t, i18n.English, service, "list", "--json"))); diff != "" {
		t.Errorf("phpv list --json (-want +got):\n%s", diff)
	}
}

func TestCommands_ListSaysWhenNoVersionIsInstalled(t *testing.T) {
	t.Parallel()

	service := serviceOf(newFolder(t, nil), Options{ProductVersion: readPatch})

	english := runCommand(t, i18n.English, service, "list")
	assertRun(t, english, "No PHP version is installed. Install one with phpv install 8.5.\n")
	assertRun(t, runCommand(t, "es", service, "list"), "No hay ninguna versión de PHP instalada. Instala una con phpv install 8.5.\n")

	want := map[string]any{"versions": []any{}}
	if diff := cmp.Diff(want, decodeJSON(t, runCommand(t, i18n.English, service, "list", "--json"))); diff != "" {
		t.Errorf("phpv list --json with no version (-want +got):\n%s", diff)
	}
}

func TestCommands_ListRemoteMarksTheInstalledVersionsAndTheUpdates(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t,
		phpbuildtest.Build{Version: "7.4.33", Compiler: "vc15", Archived: true},
		phpbuildtest.Build{Version: "8.4.16", Compiler: "vs17"},
		phpbuildtest.Build{Version: "8.5.13", Compiler: "vs17"},
	)
	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.1"})
	service := serviceOf(h, Options{ProductVersion: readPatch, Client: download.New(download.Options{}), Sources: phpbuild.Sources{Downloads: server.URL}})

	assertRun(t, runCommand(t, i18n.English, service, "list", "--remote"), ""+
		"7.4  7.4.33\n"+
		"8.4  8.4.16  installed\n"+
		"8.5  8.5.13  8.5.1 installed: run phpv update 8.5\n")
	assertRun(t, runCommand(t, "es", service, "list", "--remote"), ""+
		"7.4  7.4.33\n"+
		"8.4  8.4.16  instalada\n"+
		"8.5  8.5.13  8.5.1 instalada: ejecuta phpv update 8.5\n")
	assertRun(t, runCommand(t, i18n.English, service, "list", "--remote=false"), "  8.4  8.4.16\n  8.5  8.5.1\n")

	want := map[string]any{"versions": []any{
		map[string]any{"minor": "7.4", "patch": "7.4.33", "installed_patch": ""},
		map[string]any{"minor": "8.4", "patch": "8.4.16", "installed_patch": "8.4.16"},
		map[string]any{"minor": "8.5", "patch": "8.5.13", "installed_patch": "8.5.1"},
	}}
	if diff := cmp.Diff(want, decodeJSON(t, runCommand(t, i18n.English, service, "list", "--remote", "--json"))); diff != "" {
		t.Errorf("phpv list --remote --json (-want +got):\n%s", diff)
	}
}

func TestCommands_CurrentPrintsTheActivePatch(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13", "8.4": ""})
	activate(t, h, "8.5")
	service := serviceOf(h, Options{ProductVersion: readPatch})

	assertRun(t, runCommand(t, i18n.English, service, "current"), "8.5.13\n")

	want := map[string]any{"minor": "8.5", "patch": "8.5.13"}
	if diff := cmp.Diff(want, decodeJSON(t, runCommand(t, i18n.English, service, "current", "--json"))); diff != "" {
		t.Errorf("phpv current --json (-want +got):\n%s", diff)
	}

	activate(t, h, "8.4")
	assertRun(t, runCommand(t, i18n.English, service, "current"), "8.4\n")
}

func TestCommands_UsePrintsTheActivePatchAndWarnsAboutThePathOnStderr(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	activate(t, h, "8.4")
	other := phpFolder(t)
	sep := string(os.PathListSeparator)

	cases := []struct {
		name   string
		lang   i18n.Lang
		path   string
		stdout string
		stderr string
	}{
		{name: "current_first", lang: i18n.English, path: h.CurrentPath() + sep + other, stdout: "Using PHP 8.5 (8.5.13).\n"},
		{name: "spanish", lang: "es", path: h.CurrentPath(), stdout: "Usando PHP 8.5 (8.5.13).\n"},
		{name: "no_php", lang: i18n.English, path: "", stdout: "Using PHP 8.5 (8.5.13).\n",
			stderr: "No php.exe is in the PATH. Run phpv setup, then open a new terminal.\n"},
		{name: "another_first", lang: "es", path: other + sep + h.CurrentPath(), stdout: "Usando PHP 8.5 (8.5.13).\n",
			stderr: "El primer php.exe del PATH no es el de la versión activa: está en " + other + ".\n"},
	}

	for _, tc := range cases {
		service := serviceOf(h, Options{ProductVersion: readPatch, SearchPath: tc.path})

		want := commandRun{stdout: tc.stdout, stderr: tc.stderr}
		if got := runCommand(t, tc.lang, service, "use", "8.5"); got != want {
			t.Errorf("%s: phpv use 8.5 = %+v, want %+v", tc.name, got, want)
		}
	}
}

func TestCommands_UseAsJSONKeepsTheWarningInTheResult(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})
	other := phpFolder(t)

	cases := []struct {
		path string
		want map[string]any
	}{
		{path: "", want: map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "php_not_in_path", "other_php": ""}},
		{path: other, want: map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "other_php_first", "other_php": other}},
	}

	for _, tc := range cases {
		service := serviceOf(h, Options{ProductVersion: readPatch, SearchPath: tc.path})

		got := runCommand(t, i18n.English, service, "use", "8.5", "--json")
		if diff := cmp.Diff(tc.want, decodeJSON(t, got)); diff != "" || got.stderr != "" || got.code != 0 {
			t.Errorf("phpv use 8.5 --json with PATH %q = exit %d, stderr %q, (-want +got):\n%s", tc.path, got.code, got.stderr, diff)
		}
	}
}

func TestCommands_UseOfAVersionWithoutAPatchNamesItsMinorVersionOnce(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})
	noVersionResource := func(path string) (string, error) {
		return "", fmt.Errorf("read the product version of %s: no version resource", path)
	}
	service := serviceOf(h, Options{ProductVersion: noVersionResource, SearchPath: h.CurrentPath()})

	assertRun(t, runCommand(t, i18n.English, service, "use", "8.5"), "Using PHP 8.5.\n")
	assertRun(t, runCommand(t, "es", service, "use", "8.5"), "Usando PHP 8.5.\n")

	want := map[string]any{"minor": "8.5", "patch": "", "path_warning": "", "other_php": ""}
	if diff := cmp.Diff(want, decodeJSON(t, runCommand(t, i18n.English, service, "use", "8.5", "--json"))); diff != "" {
		t.Errorf("phpv use 8.5 --json of a php.exe without a version resource (-want +got):\n%s", diff)
	}
}

// failure is a run of a command that fails: what it runs against, and the
// code and exit code it must end with.
type failure struct {
	name    string
	args    []string
	service func(t *testing.T) func() (*Service, error)
	code    string
	exit    int
}

// installed returns what builds a Service of a phpv folder where 8.4 is
// installed and active.
func installed(t *testing.T) func() (*Service, error) {
	t.Helper()

	h := newFolder(t, map[string]string{"8.4": "8.4.16"})
	activate(t, h, "8.4")

	return serviceOf(h, Options{ProductVersion: readPatch})
}

// withoutJunctions returns what builds a Service of a phpv folder on a
// volume that cannot hold junctions, where 8.4 is installed and active.
func withoutJunctions(t *testing.T) func() (*Service, error) {
	t.Helper()

	h := newFolder(t, map[string]string{"8.4": "8.4.16"})
	activate(t, h, "8.4")

	return serviceOf(h, Options{ProductVersion: readPatch, CheckJunctionVolume: refusingVolume})
}

// failures returns the ways the version commands fail.
func failures() []failure {
	return slices.Concat(useFailures(), installFailures(), updateFailures())
}

// useFailures returns the ways phpv list, current and use fail.
func useFailures() []failure {
	return []failure{
		{name: "use_not_a_minor_version", args: []string{"use", "8"}, service: installed, code: "version_invalid", exit: 2},
		{name: "use_a_patch", args: []string{"use", "8.4.16"}, service: installed, code: "version_invalid", exit: 2},
		{name: "use_empty", args: []string{"use", ""}, service: installed, code: "version_invalid", exit: 2},
		{name: "use_no_version", args: []string{"use"}, service: installed, code: "usage", exit: 2},
		{name: "use_two_versions", args: []string{"use", "8.4", "8.5"}, service: installed, code: "usage", exit: 2},
		{name: "list_an_argument", args: []string{"list", "8.4"}, service: installed, code: "usage", exit: 2},
		{name: "current_an_argument", args: []string{"current", "8.4"}, service: installed, code: "usage", exit: 2},
		{name: "use_not_installed", args: []string{"use", "8.5"}, service: installed, code: "version_not_installed", exit: 1},
		{name: "current_none", args: []string{"current"}, service: func(t *testing.T) func() (*Service, error) {
			t.Helper()

			return serviceOf(newFolder(t, map[string]string{"8.4": "8.4.16"}), Options{ProductVersion: readPatch})
		}, code: "no_active_version", exit: 1},
		{name: "use_current_is_a_folder", args: []string{"use", "8.4"}, service: func(t *testing.T) func() (*Service, error) {
			t.Helper()

			h := newFolder(t, map[string]string{"8.4": "8.4.16"})
			if err := os.Mkdir(h.CurrentPath(), 0o750); err != nil {
				t.Fatal(err)
			}

			return serviceOf(h, Options{ProductVersion: readPatch})
		}, code: "current_not_junction", exit: 1},
		{name: "use_locked", args: []string{"use", "8.4"}, service: lockedFolder, code: "locked", exit: 1},
		{name: "use_volume_without_junctions", args: []string{"use", "8.4"}, service: withoutJunctions, code: "junction_unsupported", exit: 1},
		{name: "list_remote_unreachable", args: []string{"list", "--remote"}, service: func(t *testing.T) func() (*Service, error) {
			t.Helper()

			server := phpbuildtest.NewServer(t)
			opts := Options{ProductVersion: readPatch, Client: download.New(download.Options{}), Sources: phpbuild.Sources{Downloads: server.URL + "missing/"}}

			return serviceOf(newFolder(t, nil), opts)
		}, code: "download_failed", exit: 1},
		{name: "no_phpv_folder", args: []string{"list"}, service: func(*testing.T) func() (*Service, error) {
			return func() (*Service, error) { return nil, home.ErrNoRoot }
		}, code: console.CodeUnexpected, exit: 1},
	}
}

// lockedFolder returns what builds a Service of a phpv folder whose lock
// another writer holds until the test ends.
func lockedFolder(t *testing.T) func() (*Service, error) {
	t.Helper()

	h := newFolder(t, map[string]string{"8.4": "8.4.16"})

	lock, err := h.Lock(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := lock.Release(); err != nil {
			t.Error(err)
		}
	})

	return serviceOf(h, Options{ProductVersion: readPatch})
}

// errorBody is the error of a --json run.
type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
}

// decodeError decodes the error that a --json run printed.
func decodeError(t *testing.T, got commandRun) errorBody {
	t.Helper()

	var document struct {
		Error errorBody `json:"error"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("decode %q: %v", got.stdout, err)
	}

	return document.Error
}

// assertTranslated fails on an empty text, and on a key printed in place
// of its missing text.
func assertTranslated(t *testing.T, args []string, texts ...string) {
	t.Helper()

	for _, text := range texts {
		if text == "" || strings.Contains(text, "versions.") {
			t.Errorf("phpv %v prints %q, want a text of the translation files", args, text)
		}
	}
}

func TestCommands_EachErrorHasItsCodeTextsAndExitCode(t *testing.T) {
	t.Parallel()

	for _, tc := range failures() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			service := tc.service(t)
			english := runCommand(t, i18n.English, service, append(tc.args, "--json")...)
			spanishText := runCommand(t, "es", service, tc.args...)

			got := decodeError(t, english)
			if english.code != tc.exit || got.Code != tc.code {
				t.Errorf("phpv %v --json = exit %d, code %q, want exit %d, code %q", tc.args, english.code, got.Code, tc.exit, tc.code)
			}

			assertTranslated(t, tc.args, got.Message, got.Hint, spanishText.stderr)

			if spanishText.code != tc.exit || strings.Contains(spanishText.stderr, got.Message) {
				t.Errorf("phpv %v in Spanish = exit %d, stderr %q, want exit %d in Spanish", tc.args, spanishText.code, spanishText.stderr, tc.exit)
			}
		})
	}
}

func TestErrorTable_ReportsNoActiveVersionWhateverBrokeCurrent(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16"})
	brokenCurrents()[0].apply(t, h)

	_, err := New(h, Options{ProductVersion: readPatch}).current()

	for _, row := range ErrorTable() {
		user, ok := row(err)
		if ok && user.Code != "no_active_version" {
			t.Errorf("ErrorTable() maps %v to %q first, want no_active_version", err, user.Code)
		}

		if ok {
			return
		}
	}

	t.Errorf("ErrorTable() maps no row to %v", err)
}

func TestErrorTable_MapsNothingElse(t *testing.T) {
	t.Parallel()

	for _, row := range ErrorTable() {
		if user, ok := row(errors.New("something else")); ok {
			t.Errorf("ErrorTable() maps an unknown error to %q", user.Code)
		}
	}
}
