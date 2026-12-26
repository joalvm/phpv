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
		m.succeed(t, args...)
	}

	return m
}

func TestIniList_PrintsWhatEachPHPUsesAsADocument(t *testing.T) {
	t.Parallel()

	got := settingsMachine(t).run("ini", "list", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini list --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestIniList_PrintsItsHelpInSpanish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, spanish(), "ini", "list", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv ini list --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestIniList_HasNoChangedFlag(t *testing.T) {
	t.Parallel()

	got := settingsMachine(t).run("ini", "list", "--changed")
	if got.code != 2 || got.stdout != "" || !strings.Contains(got.stderr, "--changed") {
		t.Errorf("phpv ini list --changed = exit %d, stdout %q, stderr %q, want exit 2 and the flag on stderr", got.code, got.stdout, got.stderr)
	}
}
