package app

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// assertNoData fails the test unless phpv args, on a terminal at each end,
// exits with a bad usage, prints nothing on stderr and prints only the
// document that says that asked gives no data as JSON. A screen that opened
// would draw on stdout, which is then no document.
func assertNoData(t *testing.T, args []string, asked string) {
	t.Helper()

	var stdout, stderr bytes.Buffer

	home := t.TempDir()
	code := Run(Deps{
		Args:             args,
		Stdin:            strings.NewReader(""),
		Stdout:           &stdout,
		Stderr:           &stderr,
		StdinIsTerminal:  true,
		StdoutIsTerminal: true,
		Getenv:           func(name string) string { return map[string]string{"PHPV_HOME": home}[name] },
		Getwd:            func() (string, error) { return home, nil },
	})

	var document map[string]map[string]string
	if err := json.Unmarshal(stdout.Bytes(), &document); err != nil {
		t.Errorf("phpv %v = exit %d and %q on stdout, want one document: %v", args, code, stdout.String(), err)

		return
	}

	want := map[string]map[string]string{"error": {
		"code":    console.CodeUsage,
		"message": asked + " does not give data as JSON",
		"hint":    "Run it without --json",
	}}
	if diff := cmp.Diff(want, document); diff != "" || code != console.ExitUsage || stderr.Len() > 0 {
		t.Errorf("phpv %v = exit %d, stderr %q, want exit %d and nothing on stderr; (-want +got):\n%s",
			args, code, stderr.String(), console.ExitUsage, diff)
	}
}

// commandTree returns the root of phpv and every command below it that the
// user sees.
func commandTree(t *testing.T) []*cobra.Command {
	t.Helper()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatalf("i18n.New(English) error = %v", err)
	}

	root := newRoot(translator, console.New(console.Options{Translator: translator}), Deps{})
	root.InitDefaultHelpCmd()

	tree := []*cobra.Command{root}
	for i := 0; i < len(tree); i++ {
		for _, sub := range tree[i].Commands() {
			if !sub.Hidden {
				tree = append(tree, sub)
			}
		}
	}

	return tree
}

func TestRun_TheHelpOfEveryCommandGivesNoDataAsJSON(t *testing.T) {
	t.Parallel()

	for _, cmd := range commandTree(t) {
		t.Run(cmd.CommandPath(), func(t *testing.T) {
			t.Parallel()

			path := strings.Fields(cmd.CommandPath())[1:]
			assertNoData(t, slices.Concat(path, []string{"--help", "--json"}), cmd.CommandPath()+" --help")
		})
	}
}

// A group, phpv itself included, has no data of its own: alone, it prints
// its help, which a script cannot read.
func TestRun_EveryGroupAloneGivesNoDataAsJSON(t *testing.T) {
	t.Parallel()

	for _, cmd := range commandTree(t) {
		if !cmd.HasSubCommands() {
			continue
		}

		t.Run(cmd.CommandPath(), func(t *testing.T) {
			t.Parallel()

			path := strings.Fields(cmd.CommandPath())[1:]
			assertNoData(t, slices.Concat(path, []string{"--json"}), cmd.CommandPath())
		})
	}
}

func TestRun_ACommandThatPrintsOnlyTextRefusesJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args  []string
		asked string
	}{
		{args: nil, asked: "phpv"},
		{args: []string{"config"}, asked: "phpv config"},
		{args: []string{"config", "--force"}, asked: "phpv config"},
		{args: []string{"ext"}, asked: "phpv ext"},
		{args: []string{"ini"}, asked: "phpv ini"},
		{args: []string{"help"}, asked: "phpv help"},
		{args: []string{"help", "list"}, asked: "phpv help"},
		{args: []string{"list", "-h"}, asked: "phpv list --help"},
		{args: []string{"--version", "--help"}, asked: "phpv --help"},
		{args: []string{"completion", "powershell"}, asked: "phpv completion"},
		{args: []string{"completion", "bash"}, asked: "phpv completion"},
		{args: []string{"completion", "zsh"}, asked: "phpv completion"},
		{args: []string{"completion", "fish"}, asked: "phpv completion"},
	}

	for _, tc := range tests {
		for name, args := range map[string][]string{
			"before": slices.Concat([]string{"--json"}, tc.args),
			"after":  slices.Concat(tc.args, []string{"--json"}),
		} {
			t.Run(name+"_"+strings.Join(args, "_"), func(t *testing.T) {
				t.Parallel()

				assertNoData(t, args, tc.asked)
			})
		}
	}
}

// completion without its shell fails on its argument, before there is any
// text to refuse.
func TestRun_CompletionWithoutAShellIsStillItsOwnUsageError(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer

	code := Run(Deps{
		Args:   []string{"completion", "--json"},
		Stdout: &stdout,
		Stderr: &stderr,
		Getenv: func(string) string { return "" },
	})
	if code != console.ExitUsage || strings.Contains(stdout.String(), "as JSON") || !strings.Contains(stdout.String(), `"usage"`) {
		t.Errorf("phpv completion --json = exit %d, %q, want the usage error of its missing shell", code, stdout.String())
	}
}
