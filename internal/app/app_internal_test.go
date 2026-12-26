package app

import (
	"bytes"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
)

func TestReadGlobalFlags_ReadsYes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want bool
	}{
		{name: "absent", args: []string{"list"}, want: false},
		{name: "alone", args: []string{"--yes"}, want: true},
		{name: "after_the_command", args: []string{"install", "8.5", "--yes"}, want: true},
		{name: "true", args: []string{"--yes=true"}, want: true},
		{name: "false", args: []string{"--yes=false"}, want: false},
		{name: "value_that_does_not_parse", args: []string{"--yes=maybe"}, want: false},
		{name: "last_one_wins", args: []string{"--yes", "--yes=false"}, want: false},
		{name: "after_double_dash", args: []string{"--", "--yes"}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := readGlobalFlags(tc.args).yes; got != tc.want {
				t.Errorf("readGlobalFlags(%q).yes = %v, want %v", tc.args, got, tc.want)
			}
		})
	}
}

func TestReadGlobalFlags_ReadsNoColor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want bool
	}{
		{name: "absent", args: []string{"ext", "list"}, want: false},
		{name: "alone", args: []string{"--no-color"}, want: true},
		{name: "after_the_command", args: []string{"ext", "list", "--no-color"}, want: true},
		{name: "false", args: []string{"--no-color=false"}, want: false},
		{name: "last_one_wins", args: []string{"--no-color=false", "--no-color"}, want: true},
		{name: "after_double_dash", args: []string{"--", "--no-color"}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := readGlobalFlags(tc.args).noColor; got != tc.want {
				t.Errorf("readGlobalFlags(%q).noColor = %v, want %v", tc.args, got, tc.want)
			}
		})
	}
}

func TestShowColor_NeedsAStdoutThatShowsColorAndNothingThatTurnsItOff(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		stdout bool
		flags  globalFlags
		env    map[string]string
		want   bool
	}{
		{name: "stdout_without_color", want: false},
		{name: "stdout_with_color", stdout: true, want: true},
		{name: "no_color_flag", stdout: true, flags: globalFlags{noColor: true}, want: false},
		{name: "json", stdout: true, flags: globalFlags{json: true}, want: false},
		{name: "no_color_variable", stdout: true, env: map[string]string{"NO_COLOR": "1"}, want: false},
		{name: "no_color_variable_with_any_value", stdout: true, env: map[string]string{"NO_COLOR": "0"}, want: false},
		{name: "empty_no_color_variable", stdout: true, env: map[string]string{"NO_COLOR": ""}, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			deps := Deps{StdoutColor: tc.stdout, Getenv: func(name string) string { return tc.env[name] }}

			if got := showColor(deps, tc.flags); got != tc.want {
				t.Errorf("showColor(stdout color %v, %+v, %v) = %v, want %v", tc.stdout, tc.flags, tc.env, got, tc.want)
			}
		})
	}
}

func TestShowStderrColor_LooksAtStderrAloneAndAtTheSameSwitches(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		stdout bool
		stderr bool
		flags  globalFlags
		env    map[string]string
		want   bool
	}{
		{name: "stderr_without_color", stdout: true, want: false},
		{name: "stderr_with_color_and_stdout_without", stderr: true, want: true},
		{name: "both_with_color", stdout: true, stderr: true, want: true},
		{name: "no_color_flag", stderr: true, flags: globalFlags{noColor: true}, want: false},
		{name: "json", stderr: true, flags: globalFlags{json: true}, want: false},
		{name: "no_color_variable", stderr: true, env: map[string]string{"NO_COLOR": "1"}, want: false},
		{name: "empty_no_color_variable", stderr: true, env: map[string]string{"NO_COLOR": ""}, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			deps := Deps{StdoutColor: tc.stdout, StderrColor: tc.stderr, Getenv: func(name string) string { return tc.env[name] }}

			if got := showStderrColor(deps, tc.flags); got != tc.want {
				t.Errorf("showStderrColor(stdout %v, stderr %v, %+v, %v) = %v, want %v", tc.stdout, tc.stderr, tc.flags, tc.env, got, tc.want)
			}
		})
	}
}

func TestNewConsole_AsksWithYesStdinAndTheTerminalState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		stdin, stderr bool
		flags         globalFlags
		want          bool
		asked         bool
	}{
		{name: "terminals", stdin: true, stderr: true, want: false, asked: true},
		{name: "terminals_and_yes", stdin: true, stderr: true, flags: globalFlags{yes: true}, want: true},
		{name: "terminals_and_json", stdin: true, stderr: true, flags: globalFlags{json: true}, want: false},
		{name: "stderr_a_file", stdin: true, want: false},
		{name: "stdin_no_terminal", stderr: true, want: false},
		{name: "no_terminal", want: false},
		{name: "no_terminal_and_yes", flags: globalFlags{yes: true}, want: true},
	}

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatalf("i18n.New(English) error = %v", err)
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var stderr bytes.Buffer

			deps := Deps{
				Stdout: &bytes.Buffer{}, Stderr: &stderr, Stdin: strings.NewReader("n\n"),
				StdinIsTerminal: tc.stdin, StderrIsTerminal: tc.stderr,
			}

			got, err := newConsole(deps, tc.flags, translator).Ask("phpini.edit_again")
			if err != nil || got != tc.want {
				t.Errorf("Ask() = %v, %v, want %v and no error", got, err, tc.want)
			}

			if asked := stderr.Len() > 0; asked != tc.asked {
				t.Errorf("Ask() printed %q on stderr, want a question printed: %v", stderr.String(), tc.asked)
			}
		})
	}
}

func TestRun_EveryCommandShowsTheGlobalFlagsInItsHelp(t *testing.T) {
	t.Parallel()

	for _, lang := range []i18n.Lang{i18n.English, "es"} {
		translator, err := i18n.New(lang)
		if err != nil {
			t.Fatalf("i18n.New(%s) error = %v", lang, err)
		}

		lines := map[string]*regexp.Regexp{
			"--yes":      flagLine("yes", translator.Text("app.flag_yes")),
			"--no-color": flagLine("no-color", translator.Text("app.flag_no_color")),
		}

		for _, path := range commandPaths(t, translator) {
			// No option changes the script of completion, so its help lists none.
			if slices.Equal(path, []string{"completion"}) {
				continue
			}

			t.Run(string(lang)+"_"+strings.Join(append([]string{"phpv"}, path...), "_"), func(t *testing.T) {
				t.Parallel()

				assertShowsGlobalFlags(t, lang, path, lines)
			})
		}
	}
}

// assertShowsGlobalFlags fails the test unless the help of phpv <path> in
// lang has the line of each flag of lines, and shows no value for an
// on/off flag.
func assertShowsGlobalFlags(t *testing.T, lang i18n.Lang, path []string, lines map[string]*regexp.Regexp) {
	t.Helper()

	help := helpOf(t, lang, path)

	for flag, line := range lines {
		if !line.MatchString(help) {
			t.Errorf("phpv %v --help shows no line for %s with its text in %s:\n%s", path, flag, lang, help)
		}
	}

	if strings.Contains(help, "[=") {
		t.Errorf("phpv %v --help shows the value of an on/off flag:\n%s", path, help)
	}
}

// flagLine returns the pattern of the line of the help that shows --name
// with its text, which may go on the lines that follow.
func flagLine(name, text string) *regexp.Regexp {
	words := strings.Fields(text)
	for i, word := range words {
		words[i] = regexp.QuoteMeta(word)
	}

	return regexp.MustCompile(`(?m)^ +--` + regexp.QuoteMeta(name) + ` +` + strings.Join(words, `\s+`) + `$`)
}

// helpOf returns what phpv <path> --help prints in lang, and stops the
// test unless it exits with 0 and prints nothing on stderr.
func helpOf(t *testing.T, lang i18n.Lang, path []string) string {
	t.Helper()

	var stdout, stderr bytes.Buffer

	code := Run(Deps{
		Args:   slices.Concat(path, []string{"--help"}),
		Stdout: &stdout,
		Stderr: &stderr,
		Getenv: func(name string) string { return map[string]string{"PHPV_LANG": string(lang)}[name] },
	})
	if code != 0 || stderr.Len() > 0 {
		t.Fatalf("phpv %v --help = exit %d, stderr %q, want exit 0", path, code, stderr.String())
	}

	return stdout.String()
}

// commandPaths returns the path of every command of phpv below the root,
// like [completion]. The help of phpv itself lists commands and no flags.
func commandPaths(t *testing.T, translator *i18n.Translator) [][]string {
	t.Helper()

	root := newRoot(translator, console.New(console.Options{Translator: translator}), Deps{})
	root.InitDefaultHelpCmd()

	var paths [][]string

	var walk func(cmd *cobra.Command)

	walk = func(cmd *cobra.Command) {
		for _, sub := range cmd.Commands() {
			if sub.Hidden {
				continue
			}

			paths = append(paths, strings.Fields(sub.CommandPath())[1:])
			walk(sub)
		}
	}

	walk(root)

	if len(paths) < 5 {
		t.Fatalf("phpv has commands %v, want completion, help, list, current and use at least", paths)
	}

	return paths
}

// matchedRow returns the user error that the first row of the table that
// matches err builds, and whether one does.
func matchedRow(err error) (*console.UserError, bool) {
	for _, row := range errorTable() {
		if user, ok := row(err); ok {
			return user, true
		}
	}

	return nil, false
}

func TestErrorTable_APHPThatOutlivedItsWaitIsAPHPTimeoutWhateverWrapsIt(t *testing.T) {
	t.Parallel()

	timeout := &phpexec.TimeoutError{Exe: `C:\phpv\versions\8.5\php.exe`, Wait: 30 * time.Second}

	tests := []struct {
		name string
		err  error
	}{
		{name: "alone", err: timeout},
		{name: "in_a_php_that_did_not_run", err: &phpini.PHPError{Version: "8.5", Err: timeout}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := matchedRow(tc.err)
			if !ok {
				t.Fatalf("no row of the error table matches %v", tc.err)
			}

			want := console.UserError{
				Code:        "php_timeout",
				MessageKey:  "app.php_timeout",
				MessageArgs: []any{timeout.Exe, 30.0},
				HintKey:     "app.php_timeout_hint",
			}
			if diff := cmp.Diff(want, *got); diff != "" {
				t.Errorf("the row of %v (-want +got):\n%s", tc.err, diff)
			}
		})
	}
}

func TestErrorTable_AReadOnlyFileIsFileReadOnlyWhateverWrapsIt(t *testing.T) {
	t.Parallel()

	readOnly := &home.ReadOnlyError{Path: `C:\phpv\versions\8.5\php.ini`}

	tests := []struct {
		name string
		err  error
	}{
		{name: "alone", err: readOnly},
		{name: "in_a_rename_that_failed", err: &phpini.RenameError{Versions: []string{"8.5"}, Err: errors.Join(readOnly, os.ErrPermission)}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := matchedRow(tc.err)
			if !ok {
				t.Fatalf("no row of the error table matches %v", tc.err)
			}

			want := console.UserError{
				Code:        "file_read_only",
				MessageKey:  "app.file_read_only",
				MessageArgs: []any{readOnly.Path},
				HintKey:     "app.file_read_only_hint",
			}
			if diff := cmp.Diff(want, *got); diff != "" {
				t.Errorf("the row of %v (-want +got):\n%s", tc.err, diff)
			}
		})
	}
}

func TestErrorTable_AFileThatCannotBeWrittenIsWriteFailedWhateverItCameFrom(t *testing.T) {
	t.Parallel()

	const path = `C:\phpv\versions\.tmp-8.5.zip`

	write := &platform.WriteError{Path: path, Err: os.ErrPermission}

	tests := []struct {
		name string
		err  error
	}{
		{name: "alone", err: write},
		{name: "a_download_that_no_disk_took", err: &download.SourcesError{Failures: []download.SourceFailure{{URL: "https://example.com/php.zip", Err: write}}}},
		{name: "a_download_that_cannot_take_its_place", err: &download.ReplaceError{URL: "https://example.com/php.zip", Dest: path, Err: os.ErrPermission}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := matchedRow(tc.err)
			if !ok {
				t.Fatalf("no row of the error table matches %v", tc.err)
			}

			want := console.UserError{
				Code:        "write_failed",
				MessageKey:  "app.write_failed",
				MessageArgs: []any{path},
				HintKey:     "app.write_failed_hint",
			}
			if diff := cmp.Diff(want, *got); diff != "" {
				t.Errorf("the row of %v (-want +got):\n%s", tc.err, diff)
			}
		})
	}
}
