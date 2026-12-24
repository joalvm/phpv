package phpini

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// reordered returns text, a php.ini that phpv wrote, with the lines of its
// block in the opposite order, a comment among them and its hash right again,
// as another phpv could have written it.
func reordered(t *testing.T, text string) string {
	t.Helper()

	rest, _, ok := cutHashLine([]byte(text))
	if !ok {
		t.Fatalf("the php.ini has no %s line:\n%s", hashPrefix, text)
	}

	base, block, ok := strings.Cut(string(rest), blockMarker+"\n")
	if !ok {
		t.Fatalf("the php.ini has no block of phpv:\n%s", text)
	}

	lines := strings.Split(strings.TrimSuffix(block, "\n"), "\n")
	slices.Reverse(lines)

	body := base + blockMarker + "\n; a comment\n"
	tail := strings.Join(lines, "\n") + "\n"

	return body + hashPrefix + textHash([]byte(body+tail)) + "\n" + tail
}

func TestStale_IsAPHPIniThatIsMissingOrNoLongerHasTheSettings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		change func(t *testing.T, h home.Home)
		want   []string
	}{
		{"current", func(*testing.T, home.Home) {}, nil},
		{
			"a_setting_changed_in_a_layer",
			func(t *testing.T, h home.Home) {
				t.Helper()
				putLayer(t, h.GlobalLayerPath(), "[settings]\nmemory_limit = \"1G\"\n")
			},
			[]string{"8.4", "8.5"},
		},
		{
			"an_extension_turned_on_in_a_layer",
			func(t *testing.T, h home.Home) {
				t.Helper()
				putLayer(t, h.GlobalLayerPath(), "[extensions]\ngd = true\n[settings]\nmemory_limit = \"512M\"\n")
			},
			[]string{"8.4", "8.5"},
		},
		{
			"a_missing_php_ini",
			func(t *testing.T, h home.Home) {
				t.Helper()

				if err := os.Remove(iniPath(t, h, "8.5")); err != nil {
					t.Fatalf("remove the php.ini of 8.5: %v", err)
				}
			},
			[]string{"8.5"},
		},
		{
			"the_same_directives_in_another_order",
			func(t *testing.T, h home.Home) {
				t.Helper()
				handEdit(t, h, "8.5", func(text string) string { return reordered(t, text) })
			},
			nil,
		},
		{
			"edited_by_hand",
			func(t *testing.T, h home.Home) {
				t.Helper()
				handEdit(t, h, "8.5", appendLines("memory_limit = 2G\n"))
			},
			nil,
		},
		{
			"an_extension_of_a_version_layer_that_its_build_lacks",
			func(t *testing.T, h home.Home) {
				t.Helper()

				path, err := h.LayerPath("8.5")
				if err != nil {
					t.Fatalf("LayerPath(8.5) error = %v", err)
				}

				putLayer(t, path, "[extensions]\nimagick = true\n")
			},
			nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			applyOK(t, s, memoryLimit(), ApplyOptions{})
			tc.change(t, h)

			for _, minor := range []string{"8.4", "8.5"} {
				phpexectest.Refuse(t, versionFolder(t, h, minor), 1)
			}

			got, err := s.Stale([]string{"8.4", "8.5"})
			if err != nil {
				t.Fatalf("Stale() error = %v, want none, with no PHP started", err)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("Stale() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestCommands_EveryLatePHPIniIsOneWarning(t *testing.T) {
	t.Parallel()

	_, s := afterAFailedRename(t, "8.4", "8.5")

	said := runCommand(t, i18n.English, s, "ext", "list", "gd")
	if !strings.Contains(said.stdout, "The php.ini of PHP 8.4 and 8.5 does not have your settings yet.") || strings.Count(said.stdout, "phpv ini import") != 1 {
		t.Errorf("phpv ext list gd = %+v, want one warning for both versions, and its next step once", said)
	}
}

func TestCommands_ALatePHPIniIsSaidByEveryCommandThatReads(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args []string
		late bool
	}{
		{[]string{"ext", "list", "gd"}, true},
		{[]string{"ini", "list", "memory_limit"}, true},
		{[]string{"ini", "get", "memory_limit", "--php", "8.4"}, true},
		{[]string{"ini", "get", "memory_limit", "--php", "8.5"}, false},
	}

	for _, tc := range tests {
		t.Run(strings.Join(tc.args, "_"), func(t *testing.T) {
			t.Parallel()

			_, s := afterAFailedRename(t, "8.4")

			said := runCommand(t, i18n.English, s, tc.args...)
			warned := strings.Contains(said.stdout, "PHP 8.4 does not have your settings yet.")

			if said.code != 0 || warned != tc.late || warned != strings.Contains(said.stdout, "phpv ini import") {
				t.Errorf("phpv %v = %+v, want the warning and its next step: %v", tc.args, said, tc.late)
			}

			want := []Notice{}
			if tc.late {
				want = []Notice{{Code: NoticeIniStale, Version: "8.4"}}
			}

			var document struct {
				Notices []Notice `json:"notices"`
			}

			got := runCommand(t, i18n.English, s, append(tc.args, "--json")...)
			if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
				t.Fatalf("phpv %v --json = %+v: %v", tc.args, got, err)
			}

			if diff := cmp.Diff(want, document.Notices); diff != "" {
				t.Errorf("notices of phpv %v --json mismatch (-want +got):\n%s", tc.args, diff)
			}
		})
	}
}

func TestLoadedExtensions_WhatALatePHPIniDoesNotAskForIsOff(t *testing.T) {
	t.Parallel()

	_, s := afterAFailedRename(t, "8.4")

	got, err := s.LoadedExtensions(t.Context(), "8.4")
	if err != nil {
		t.Fatalf("LoadedExtensions(8.4) error = %v", err)
	}

	for _, row := range got.Extensions {
		if row.Name == "gd" && row.States["8.4"] != LoadOff {
			t.Errorf("gd in the late 8.4 = %q, want %q: its php.ini does not ask for it yet", row.States["8.4"], LoadOff)
		}
	}
}

func TestImport_WithoutAVersionBringsTheLatePHPIniUpToDate(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeBuild(t, versionFolder(t, h, "8.3"), phpexectest.Build(t), map[string]platformtest.PE{"gd": moduleDLL()})
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	old := readFile(t, iniPath(t, h, "8.3"))
	applyOK(t, s, gdOn(), ApplyOptions{})
	writeFile(t, iniPath(t, h, "8.3"), old)
	handEdit(t, h, "8.5", appendLines("max_execution_time = 7\n"))

	got := runCommand(t, i18n.English, s, "ini", "import", "--json")

	var document ImportResult
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || got.code != 0 {
		t.Fatalf("phpv ini import --json = %+v: %v", got, err)
	}

	refreshed := ImportedVersion{Version: "8.3", Imported: []ChangedName{}, LeftOut: []LeftOut{}, Written: true}
	if len(document.Versions) != 2 || document.Versions[1].Version != "8.5" {
		t.Fatalf("phpv ini import took %+v, want 8.3 and 8.5: 8.4 is up to date", document.Versions)
	}

	if diff := cmp.Diff(refreshed, document.Versions[0]); diff != "" {
		t.Errorf("the late version mismatch (-want +got):\n%s", diff)
	}

	if stale, err := s.Stale([]string{"8.3", "8.4", "8.5"}); err != nil || len(stale) > 0 {
		t.Errorf("Stale() after the import = %v, %v; want none", stale, err)
	}
}

func TestImport_SaysThatALatePHPIniHasTheSettingsNow(t *testing.T) {
	t.Parallel()

	_, s := afterAFailedRename(t, "8.4")

	got := runCommand(t, i18n.English, s, "ini", "import")
	if want := "The php.ini of PHP 8.4 is up to date with your settings now."; got.code != 0 || !strings.Contains(got.stdout, want) {
		t.Errorf("phpv ini import = %+v, want %q", got, want)
	}
}

func TestImport_AReadOnlyLatePHPIniStopsIt(t *testing.T) {
	t.Parallel()

	h, s := afterAFailedRename(t, "8.4")
	platformtest.ReadOnly(t, iniPath(t, h, "8.4"))

	_, err := s.Import(t.Context(), ImportRequest{})
	if _, ok := errors.AsType[*home.ReadOnlyError](err); !ok {
		t.Errorf("Import() error = %v, want a *home.ReadOnlyError", err)
	}
}
