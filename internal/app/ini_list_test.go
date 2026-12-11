package app_test

import (
	"strings"
	"testing"
)

// settingsMachine returns extMachine with memory_limit set in the global
// layer, post_max_size set in the layer of 8.5 and nosuch.directive, which
// no PHP knows, set in the global layer. Version 8.4 is the active one.
func settingsMachine(t *testing.T) machine {
	t.Helper()

	m := extMachine(t)

	for _, args := range [][]string{
		{"ini", "set", "memory_limit", "512M"},
		{"ini", "set", "post_max_size", "30M", "--php", "8.5"},
		{"ini", "set", "nosuch.directive", "1"},
	} {
		if got := m.run(args...); got.code != 0 {
			t.Fatalf("phpv %v = %+v, want exit 0", args, got)
		}
	}

	return m
}

func TestIniList_PrintsTheMatrixAsATable(t *testing.T) {
	t.Parallel()

	got := settingsMachine(t).run("ini", "list", "--changed")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini list --changed = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestIniList_PrintsTheMatrixInSpanish(t *testing.T) {
	t.Parallel()

	got := settingsMachine(t).in("es").run("ini", "list", "--changed")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini list --changed in Spanish = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestIniList_PrintsTheMatrixAsADocument(t *testing.T) {
	t.Parallel()

	got := settingsMachine(t).run("ini", "list", "--changed", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini list --changed --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestIniList_WithATextAndPHPKeepsTheDirectivesPHPKnows(t *testing.T) {
	t.Parallel()

	got := settingsMachine(t).run("ini", "list", "OPCACHE", "--php", "8.5")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini list OPCACHE --php 8.5 = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestIniList_PaintsOnlyWhereStdoutShowsColorAndTheRunAllowsIt(t *testing.T) {
	t.Parallel()

	m := settingsMachine(t)
	plain := m.run("ini", "list", "--changed")

	tests := []struct {
		name    string
		machine machine
		args    []string
		painted bool
	}{
		{name: "stdout_without_color", machine: m, painted: false},
		{name: "stdout_with_color", machine: m.colored(), painted: true},
		{name: "no_color_flag", machine: m.colored(), args: []string{"--no-color"}, painted: false},
		{name: "no_color_variable", machine: m.colored().withEnv("NO_COLOR", "1"), painted: false},
		{name: "json", machine: m.colored(), args: []string{"--json"}, painted: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := tc.machine.run(append([]string{"ini", "list", "--changed"}, tc.args...)...)
			if got.code != 0 || got.stderr != "" {
				t.Fatalf("phpv ini list --changed %v = exit %d, stderr %q, want exit 0 and nothing on stderr", tc.args, got.code, got.stderr)
			}

			if has := strings.Contains(got.stdout, "\x1b"); has != tc.painted {
				t.Errorf("phpv ini list --changed %v prints an escape byte = %t, want %t: %q", tc.args, has, tc.painted, got.stdout)
			}

			if tc.painted {
				assertSameWhenUnpainted(t, plain.stdout, got.stdout)
			}
		})
	}
}

func TestIniList_PrintsItsHelpInSpanish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, spanish(), "ini", "list", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini list --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}
