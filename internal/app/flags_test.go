package app_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

type errorDocument struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Hint    string `json:"hint"`
	} `json:"error"`
}

func decodeError(t *testing.T, stdout string) errorDocument {
	t.Helper()

	var document errorDocument
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode %q: %v", stdout, err)
	}

	return document
}

func TestFlags_VersionAsJSON(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, nil, "--version", "--json")
	if got.code != 0 {
		t.Fatalf("phpv --version --json exit = %d, want 0; stderr %q", got.code, got.stderr)
	}

	var document map[string]string
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("decode %q: %v", got.stdout, err)
	}

	if diff := cmp.Diff(map[string]string{"version": "(devel)"}, document); diff != "" {
		t.Errorf("phpv --version --json (-want +got):\n%s", diff)
	}
}

func TestFlags_JSONFalseKeepsText(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, nil, "--json=false", "--version")
	if got.code != 0 || got.stdout != "phpv (devel)\n" {
		t.Errorf("phpv --json=false --version = exit %d, stdout %q, want exit 0 and %q", got.code, got.stdout, "phpv (devel)\n")
	}
}

func TestFlags_UsageErrorAsJSON(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, nil, "--bogus", "--json")

	if got.code != 2 || got.stderr != "" {
		t.Errorf("phpv --bogus --json = exit %d, stderr %q, want exit 2 and nothing on stderr", got.code, got.stderr)
	}

	document := decodeError(t, got.stdout)
	if document.Error.Code != "usage" || !strings.Contains(document.Error.Message, "--bogus") {
		t.Errorf("phpv --bogus --json error = %+v, want the code usage and a message naming --bogus", document.Error)
	}
}

func TestFlags_DoubleDashEndsTheFlags(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, nil, "--json", "--", "--bogus")
	if got.code != 2 {
		t.Fatalf("phpv --json -- --bogus exit = %d, want 2", got.code)
	}

	unknownFlag := decodeError(t, runPhpv(t, nil, "--json", "--bogus").stdout)

	document := decodeError(t, got.stdout)
	if document.Error.Message == unknownFlag.Error.Message || !strings.Contains(document.Error.Message, "--bogus") {
		t.Errorf("phpv --json -- --bogus message = %q, want a command named --bogus, not the flag message %q",
			document.Error.Message, unknownFlag.Error.Message)
	}
}

func TestFlags_JSONAfterDoubleDashIsAnArgument(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, nil, "--", "--json")
	if got.code != 2 || got.stdout != "" || !strings.Contains(got.stderr, "--json") {
		t.Errorf("phpv -- --json = exit %d, stdout %q, stderr %q, want a text usage error naming --json", got.code, got.stdout, got.stderr)
	}
}

func TestFlags_VerboseAddsTheChainToAUsageError(t *testing.T) {
	t.Parallel()

	quiet := runPhpv(t, nil, "--bogus")
	loud := runPhpv(t, nil, "--bogus", "--verbose")

	if loud.code != 2 {
		t.Errorf("phpv --bogus --verbose exit = %d, want 2", loud.code)
	}

	if want := quiet.stderr + consoletest.Detail("error chain: usage: unknown flag: --bogus"); loud.stderr != want {
		t.Errorf("phpv --bogus --verbose stderr = %q, want %q", loud.stderr, want)
	}
}

func TestUsage_ExitsTwoAndNamesTheBadPart(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
		args []string
		bad  string
	}{
		{name: "unknown_flag", args: []string{"--bogus"}, bad: "--bogus"},
		{name: "unknown_flag_in_spanish", env: spanish(), args: []string{"--bogus"}, bad: "--bogus"},
		{name: "list_has_no_flag_all", args: []string{"list", "--remote", "--all"}, bad: "--all"},
		{name: "unknown_shorthand", args: []string{"-x"}, bad: "-x"},
		{name: "unknown_command", args: []string{"nope"}, bad: "nope"},
		{name: "unknown_help_topic", args: []string{"help", "nope"}, bad: "nope"},
		{name: "completion_without_shell", args: []string{"completion"}, bad: "phpv completion"},
		{name: "completion_with_two_shells", args: []string{"completion", "bash", "zsh"}, bad: "phpv completion"},
		{name: "unknown_shell", args: []string{"completion", "cmd"}, bad: "cmd"},
		{name: "value_that_does_not_parse", args: []string{"--version=maybe"}, bad: "maybe"},
		{name: "flag_of_a_value_that_does_not_parse", args: []string{"--version=maybe"}, bad: "--version"},
		{name: "switch_of_a_command_with_another_value", args: []string{"list", "--remote=yes"}, bad: "--remote"},
		{name: "wrong_arguments_in_spanish", env: spanish(), args: []string{"use"}, bad: "phpv use"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runPhpv(t, tc.env, tc.args...)

			if got.code != 2 || got.stdout != "" {
				t.Errorf("phpv %v = exit %d, stdout %q, want exit 2 and nothing on stdout", tc.args, got.code, got.stdout)
			}

			if !strings.HasPrefix(got.stderr, "\n  ERROR  ") || !strings.Contains(got.stderr, tc.bad) || !strings.HasSuffix(got.stderr, "--help\n") {
				t.Errorf("phpv %v stderr = %q, want an error block naming %q with the hint to run --help", tc.args, got.stderr, tc.bad)
			}
		})
	}
}

func TestUsage_SpeaksTheChosenLanguage(t *testing.T) {
	t.Parallel()

	english := runPhpv(t, nil, "--bogus")
	spanishRun := runPhpv(t, spanish(), "--bogus")

	if english.stderr == spanishRun.stderr {
		t.Errorf("phpv --bogus printed %q in both languages, want two texts", english.stderr)
	}
}
