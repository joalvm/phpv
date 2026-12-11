package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// listMachine returns extMachine with gd on in the global layer and off in
// the layer of 8.5, so the table of phpv ext list has every kind of cell:
// on, off, inherit and, for opcache in 8.5, missing.
func listMachine(t *testing.T) machine {
	t.Helper()

	m := extMachine(t)

	for _, args := range [][]string{{"ext", "enable", "gd"}, {"ext", "disable", "gd", "--php", "8.5"}} {
		if got := m.run(args...); got.code != 0 {
			t.Fatalf("phpv %v = %+v, want exit 0", args, got)
		}
	}

	return m
}

func TestExtList_PrintsTheMatrixAsATable(t *testing.T) {
	t.Parallel()

	got := listMachine(t).run("ext", "list")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ext list = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestExtList_PrintsTheMatrixInSpanish(t *testing.T) {
	t.Parallel()

	got := listMachine(t).in("es").run("ext", "list")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ext list in Spanish = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestExtList_PrintsTheMatrixAsADocument(t *testing.T) {
	t.Parallel()

	got := listMachine(t).run("ext", "list", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ext list --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestExtList_WithPHPKeepsTheGlobalLayerAndThatVersion(t *testing.T) {
	t.Parallel()

	got := listMachine(t).run("ext", "list", "--php", "8.5")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ext list --php 8.5 = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestExtList_WithNoVersionInstalledPrintsTheHeaderAlone(t *testing.T) {
	t.Parallel()

	m := newMachine(t, nil)

	list := []string{"ext", "list"}
	assertOutput(t, list, m.run(list...), printed("extension  global\n"))
	assertOutput(t, list, m.in("es").run(list...), printed("extensión  global\n"))
	assertJSON(t, m, list, 0, map[string]any{"versions": []any{}, "extensions": []any{}})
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

			if has := strings.Contains(got.stdout, "\x1b"); has != tc.painted {
				t.Errorf("phpv ext list %v prints an escape byte = %t, want %t: %q", tc.args, has, tc.painted, got.stdout)
			}

			if tc.painted {
				assertSameWhenUnpainted(t, plain.stdout, got.stdout)
			}
		})
	}
}

// assertSameWhenUnpainted fails the test unless painted, without its
// sequences, is plain: color changes no column.
func assertSameWhenUnpainted(t *testing.T, plain, painted string) {
	t.Helper()

	var unpainted strings.Builder

	for rest := painted; rest != ""; {
		before, after, found := strings.Cut(rest, "\x1b[")
		unpainted.WriteString(before)

		if !found {
			break
		}

		_, rest, _ = strings.Cut(after, "m")
	}

	if unpainted.String() != plain {
		t.Errorf("the painted table shows %q, want what the plain table shows, %q", unpainted.String(), plain)
	}
}

func TestExtList_PaintsEachCellInItsTone(t *testing.T) {
	t.Parallel()

	got := listMachine(t).colored().run("ext", "list")

	for _, want := range []string{
		"\x1b[1mextension\x1b[0m",
		"\x1b[1m8.5\x1b[0m",
		"\x1b[32mon\x1b[0m",
		"\x1b[31moff\x1b[0m",
		"\x1b[33mmissing\x1b[0m",
		"\x1b[2m·\x1b[0m",
	} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("phpv ext list with color = %q, want it to hold %q", got.stdout, want)
		}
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
			name: "an_argument",
			args: []string{"ext", "list", "gd"},
			want: failed(2, "phpv: the number of arguments of \"phpv ext list\" must be 0. Run phpv ext list --help.\n"),
		},
		{
			name: "not_a_version",
			args: []string{"ext", "list", "--php", "8"},
			want: failed(2, "phpv: \"8\" is not a minor version of PHP. Give a minor version, like 8.5.\n"),
		},
		{
			name: "version_not_installed",
			args: []string{"ext", "list", "--php", "8.3"},
			want: failed(1, "phpv: PHP 8.3 is not installed. Install it with phpv install 8.3.\n"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertOutput(t, tc.args, m.run(tc.args...), tc.want)
		})
	}
}

func TestExtList_ALayerThatTurnsOffWhatItsVersionLacksSaysOff(t *testing.T) {
	t.Parallel()

	// 8.5 has no php_opcache.dll, and its layer turns opcache off. A DLL
	// that goes after a layer turned an extension on reads missing: the
	// layer of 8.5 is written by hand to say so for nothing.
	m := listMachine(t)

	if got := m.run("ext", "disable", "opcache", "--php", "8.5"); got.code != 0 {
		t.Fatalf("phpv ext disable opcache --php 8.5 = exit %d, stderr %q, want exit 0", got.code, got.stderr)
	}

	layer := filepath.Join(m.root, "config", "8.5.toml")
	if err := os.WriteFile(layer, []byte("[extensions]\ngd = false\nnothing = true\nopcache = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got := m.run("ext", "list")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ext list = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}
