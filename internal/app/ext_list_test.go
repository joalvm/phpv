package app_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

// listMachine returns extMachine with gd on in the global layer and off in
// the layer of 8.5, so the table of phpv ext list has built in, active and
// off cells.
func listMachine(t *testing.T) machine {
	t.Helper()

	m := extMachine(t)

	for _, args := range [][]string{{"ext", "enable", "gd"}, {"ext", "disable", "gd", "--php", "8.5"}} {
		m.succeed(t, args...)
	}

	return m
}

func TestExtList_PrintsWhatPHPLoadsAsADocument(t *testing.T) {
	t.Parallel()

	got := listMachine(t).run("ext", "list", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ext list --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestExtList_WithNoVersionInstalledSaysThereIsNothingToList(t *testing.T) {
	t.Parallel()

	m := newMachine(t, nil)

	list := []string{"ext", "list"}
	assertShows(t, list, m.run(list...), 0, "EXTENSIONS There is no extension to list")
	assertShows(t, list, m.in("es").run(list...), 0, "EXTENSIONES No hay extensiones que listar")
	assertJSON(t, m, list, 0, map[string]any{"versions": []any{}, "loaded": map[string]any{}, "extensions": []any{}, "notices": []any{}})
}

func TestExtList_PaintsOnlyWhereStdoutShowsColorAndTheRunAllowsIt(t *testing.T) {
	t.Parallel()

	m := listMachine(t)
	plain := m.run("ext", "list")

	tests := []struct {
		name    string
		machine machine
		args    []string
		painted bool
	}{
		{name: "stdout_without_color", machine: m, painted: false},
		{name: "stdout_with_color", machine: m.colored(), painted: true},
		{name: "no_color_flag", machine: m.colored(), args: []string{"--no-color"}, painted: false},
		{name: "no_color_flag_turned_off", machine: m.colored(), args: []string{"--no-color=false"}, painted: true},
		{name: "no_color_variable", machine: m.colored().withEnv("NO_COLOR", "1"), painted: false},
		{name: "empty_no_color_variable", machine: m.colored().withEnv("NO_COLOR", ""), painted: true},
		{name: "json", machine: m.colored(), args: []string{"--json"}, painted: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := tc.machine.run(append([]string{"ext", "list"}, tc.args...)...)
			if got.code != 0 || got.stderr != "" {
				t.Fatalf("phpv ext list %v = exit %d, stderr %q, want exit 0 and nothing on stderr", tc.args, got.code, got.stderr)
			}

			unpainted := consoletest.Unpainted(got.stdout)
			if has := unpainted != got.stdout; has != tc.painted {
				t.Errorf("phpv ext list %v is painted = %t, want %t: %q", tc.args, has, tc.painted, got.stdout)
			}

			// A badge is a box with a space at each side of its word, so the
			// words are the same and the spaces around them are not.
			if tc.painted && !slices.Equal(strings.Fields(unpainted), strings.Fields(plain.stdout)) {
				t.Errorf("phpv ext list %v without its color shows %q, want what the plain run shows, %q", tc.args, unpainted, plain.stdout)
			}
		})
	}
}

func TestExtList_EachErrorHasItsExitCodeAndText(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	tests := []struct {
		name string
		args []string
		want run
	}{
		{
			name: "two_arguments",
			args: []string{"ext", "list", "gd", "soap"},
			want: failed(2, consoletest.ErrorBlock("The number of arguments of \"phpv ext list\" must be at most 1", "Run phpv ext list --help")),
		},
		{
			name: "not_a_version",
			args: []string{"ext", "list", "--php", "8"},
			want: failed(2, consoletest.ErrorBlock("\"8\" is not a minor version of PHP", "Give a minor version, like 8.5")),
		},
		{
			name: "version_not_installed",
			args: []string{"ext", "list", "--php", "8.3"},
			want: failed(1, consoletest.ErrorBlock("PHP 8.3 is not installed", "Install it with phpv install 8.3")),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertOutput(t, tc.args, m.run(tc.args...), tc.want)
		})
	}
}
