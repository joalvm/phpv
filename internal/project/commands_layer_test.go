package project

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

// settingsOf returns the text of the settings of minor and of its php.ini, ""
// for a file that is not there.
func settingsOf(t *testing.T, m machine, minor string) []string {
	t.Helper()

	layer, err := m.home.LayerPath(minor)
	if err != nil {
		t.Fatal(err)
	}

	version, err := m.home.VersionPath(minor)
	if err != nil {
		t.Fatal(err)
	}

	var texts []string

	for _, path := range []string{layer, filepath.Join(version, "php.ini")} {
		data, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			t.Fatalf("read %s: %v", path, err)
		}

		texts = append(texts, string(data))
	}

	return texts
}

func TestSync_WritesTheSettingsOfTheActivePHPAndLeavesThoseOfTheOthers(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", laravelBuilds())
	m.turnOnIn(t, "8.4", "curl")

	before := settingsOf(t, m, "8.4")
	dir := projectIn(t, "shop", composerWith("acme/shop-api", "^8.2", "gd", "intl"), "")

	got := m.run(t, english(), dir, "sync", "--json")
	document := decoded(t, got)

	if got.code != 0 || document["layer"] != "8.5" {
		t.Errorf("phpv sync --json = exit %d and layer %v, want 0 and 8.5", got.code, document["layer"])
	}

	if want := []string{"gd", "intl"}; !cmp.Equal(layerOn(t, m, "8.5"), want) {
		t.Errorf("the layer of 8.5 after phpv sync turns on %v, want %v", layerOn(t, m, "8.5"), want)
	}

	if diff := cmp.Diff(before, settingsOf(t, m, "8.4")); diff != "" {
		t.Errorf("the settings and the php.ini of 8.4 after phpv sync (-before +after):\n%s", diff)
	}

	if on := globalOn(t, m); len(on) > 0 {
		t.Errorf("the global layer after phpv sync turns on %v, want nothing", on)
	}
}

func TestSync_FollowsWhatTheSettingsOfTheActivePHPSayOverThoseOfEveryVersion(t *testing.T) {
	t.Parallel()

	// Each name says what the settings of every version say of the
	// extension, and then what those of 8.5 say.
	names := []string{
		"off_off", "off_on", "off_unsaid",
		"on_off", "on_on", "on_unsaid",
		"unsaid_off", "unsaid_on", "unsaid_unsaid",
	}
	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: names}})
	m.turnOn(t, "on_off", "on_on", "on_unsaid")
	m.layerTurnsOff(t, "", "off_off", "off_on", "off_unsaid")
	m.turnOnIn(t, "8.5", "off_on", "on_on", "unsaid_on")
	m.layerTurnsOff(t, "8.5", "off_off", "on_off", "unsaid_off")

	got := m.run(t, english(), projectIn(t, "shop", composerWith("acme/shop-api", "^8.2", names...), ""), "sync", "--json")
	document := decoded(t, got)

	want := []any{
		extension("off_off", "off_in_version"), extension("off_on", "active"), extension("off_unsaid", "pending"),
		extension("on_off", "off_in_version"), extension("on_on", "active"), extension("on_unsaid", "active"),
		extension("unsaid_off", "off_in_version"), extension("unsaid_on", "active"), extension("unsaid_unsaid", "pending"),
	}
	if diff := cmp.Diff(want, document["extensions"]); diff != "" || got.code != 0 {
		t.Errorf("phpv sync --json = exit %d, extensions (-want +got):\n%s", got.code, diff)
	}

	if want := []any{changed("off_unsaid"), changed("unsaid_unsaid")}; !cmp.Equal(document["changed"], want) {
		t.Errorf("phpv sync --json changed %v, want %v", document["changed"], want)
	}

	ini := settingsOf(t, m, "8.5")[1]
	for _, name := range names {
		loads := !strings.HasSuffix(name, "_off")
		if strings.Contains(ini, "\nextension=php_"+name+".dll\n") != loads {
			t.Errorf("the php.ini of 8.5 loads %s: %v, want %v:\n%s", name, !loads, loads, ini)
		}
	}
}

func TestSync_AHandEditedPHPIniStopsItOnlyForTheActivePHP(t *testing.T) {
	t.Parallel()

	stopped := consoletest.ErrorBlock("Someone edited the php.ini of PHP 8.5 by hand",
		"Keep the edits with phpv ini import, or run the command again with --force, which replaces the php.ini and keeps a copy of it")

	tests := []struct {
		edited string
		code   int
		stderr string
	}{
		{edited: "8.4"},
		{edited: "8.5", code: 1, stderr: stopped},
	}

	for _, tc := range tests {
		t.Run(tc.edited, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, "8.5", laravelBuilds())

			version, err := m.home.VersionPath(tc.edited)
			if err != nil {
				t.Fatal(err)
			}

			writeFile(t, filepath.Join(version, "php.ini"), "; my own php.ini\n")
			before := settingsOf(t, m, tc.edited)

			got := m.run(t, english(), projectIn(t, "shop", laravelLike(), ""), "sync")
			if got.code != tc.code || !strings.HasSuffix(got.stderr, tc.stderr) {
				t.Errorf("phpv sync = exit %d, stderr %q, want exit %d and %q", got.code, got.stderr, tc.code, tc.stderr)
			}

			if diff := cmp.Diff(before, settingsOf(t, m, tc.edited)); diff != "" {
				t.Errorf("the settings and the php.ini of %s after phpv sync (-before +after):\n%s", tc.edited, diff)
			}
		})
	}
}

func TestSync_YesWritesTheSettingsOfThePHPThatItInstalls(t *testing.T) {
	t.Parallel()

	m, _ := keepFixture(t)
	before := [][]string{settingsOf(t, m, "8.4"), settingsOf(t, m, "8.5")}

	got := m.run(t, english(), projectThatAsks(t, "<8.4"), "sync", "--yes")

	installed, active := installedAndActive(t, m)
	if got.code != 0 || active != "8.3" || !slices.Equal(installed, []string{"8.3", "8.4", "8.5"}) {
		t.Fatalf("phpv sync --yes = exit %d, active %q, installed %v, want 0 and 8.3 installed and active\n%s",
			got.code, active, installed, consoletest.Shown(got.shown()))
	}

	if want := []string{"gd"}; !cmp.Equal(layerOn(t, m, "8.3"), want) {
		t.Errorf("the layer of 8.3 after phpv sync --yes turns on %v, want %v", layerOn(t, m, "8.3"), want)
	}

	if diff := cmp.Diff(before, [][]string{settingsOf(t, m, "8.4"), settingsOf(t, m, "8.5")}); diff != "" {
		t.Errorf("the settings of 8.4 and 8.5 after phpv sync --yes (-before +after):\n%s", diff)
	}
}
