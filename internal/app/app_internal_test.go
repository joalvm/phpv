package app

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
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

func TestNewConsole_AsksWithYesStdinAndTheTerminalState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		terminal bool
		flags    globalFlags
		want     bool
		asked    bool
	}{
		{name: "terminal", terminal: true, want: false, asked: true},
		{name: "terminal_and_yes", terminal: true, flags: globalFlags{yes: true}, want: true},
		{name: "terminal_and_json", terminal: true, flags: globalFlags{json: true}, want: false},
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

			deps := Deps{Stdout: &bytes.Buffer{}, Stderr: &stderr, Stdin: strings.NewReader("n\n"), StdinIsTerminal: tc.terminal}

			got, err := newConsole(deps, tc.flags, translator).Ask("Install it now?")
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

		yesLine := regexp.MustCompile(`(?m)^ +--yes +` + regexp.QuoteMeta(translator.Text("app.flag_yes")) + `$`)

		for _, path := range commandPaths(t, translator) {
			t.Run(string(lang)+"_"+strings.Join(append([]string{"phpv"}, path...), "_"), func(t *testing.T) {
				t.Parallel()

				help := helpOf(t, lang, path)

				if !yesLine.MatchString(help) {
					t.Errorf("phpv %v --help shows no line for --yes with its text in %s:\n%s", path, lang, help)
				}

				if strings.Contains(help, "[=") {
					t.Errorf("phpv %v --help shows the value of an on/off flag:\n%s", path, help)
				}
			})
		}
	}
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
// like [completion], and the root itself as an empty path.
func commandPaths(t *testing.T, translator *i18n.Translator) [][]string {
	t.Helper()

	root := newRoot(translator, console.New(console.Options{Translator: translator}), Deps{})
	root.InitDefaultHelpCmd()

	paths := [][]string{{}}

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

	if len(paths) < 6 {
		t.Fatalf("phpv has commands %v, want the root, completion, help, list, current and use at least", paths)
	}

	return paths
}
