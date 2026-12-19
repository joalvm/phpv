package versions

import (
	"os"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// updatingService returns what builds the Service of h, whose downloads.php.net
// publishes the latest builds and whose getcomposer.org is site.
func updatingService(t *testing.T, h home.Home, site *composertest.Server) func() (*Service, error) {
	t.Helper()

	opts := composerOptions(h, site)
	opts.Sources = phpbuild.Sources{Downloads: phpbuildtest.NewServer(t, latestBuilds(t)...).URL}

	return serviceOf(h, opts)
}

func TestCommands_UpdateUpdatesComposerWhenItIsThere(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T, h home.Home, site *composertest.Server)

		// line is the sentence of the report that ends it, with the line of
		// Composer in it when phpv says anything of Composer.
		line func(site *composertest.Server) string
	}{
		{name: "absent", setup: func(*testing.T, home.Home, *composertest.Server) {},
			line: func(*composertest.Server) string { return "8.5.13 UP TO DATE DONE Everything is up to date." }},
		{name: "up_to_date", setup: func(t *testing.T, h home.Home, _ *composertest.Server) {
			t.Helper()
			installedComposer(t, h, "2.11.4")
		}, line: func(*composertest.Server) string { return ".. UP TO DATE DONE Everything is up to date." }},
		{name: "updated", setup: func(t *testing.T, h home.Home, _ *composertest.Server) {
			t.Helper()
			installedComposer(t, h, "2.10.1")
		}, line: func(*composertest.Server) string { return "2.10.1 → 2.11.4 UPDATED DONE 1 update installed." }},
		{name: "replaced", setup: func(t *testing.T, h home.Home, _ *composertest.Server) {
			t.Helper()
			writePhar(t, h, "a phar of a version that phpv cannot read")
		}, line: func(*composertest.Server) string { return "2.11.4 UPDATED DONE 1 update installed." }},
		{name: "failed", setup: func(t *testing.T, h home.Home, site *composertest.Server) {
			t.Helper()
			installedComposer(t, h, "2.10.1")
			site.Fail("/versions", composertest.ServerError)
		}, line: func(site *composertest.Server) string {
			return "8.5.13 UP TO DATE WARNING Could not download " + site.URL + "/versions. → Try again with phpv update"
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, site := composerFolder(t)
			tc.setup(t, h, site)

			got := runCommand(t, i18n.English, updatingService(t, h, site), "update")
			if line := tc.line(site); got.code != 0 || got.stderr != "" || !strings.Contains(collapsed(got.stdout), line) {
				t.Errorf("phpv update = %+v, want exit 0, nothing on stderr and %q on stdout", got, line)
			}
		})
	}
}

func TestCommands_UpdateOfOneVersionLeavesComposerAlone(t *testing.T) {
	t.Parallel()

	h, site := composerFolder(t)
	installedComposer(t, h, "2.10.1")

	got := runCommand(t, i18n.English, updatingService(t, h, site), "update", "8.5")
	if line := "8.5.13 UP TO DATE DONE Everything is up to date."; !strings.Contains(collapsed(got.stdout), line) || len(site.Requests()) != 0 {
		t.Errorf("phpv update 8.5 = %+v, %d requests to getcomposer.org, want %q and none", got, len(site.Requests()), line)
	}

	if data, err := os.ReadFile(h.ComposerPharPath()); err != nil || string(data) != "stdout Composer version 2.10.1 2026-12-09 16:36:26\n" {
		t.Errorf("composer.phar after phpv update 8.5 = %q, %v, want it as it was", data, err)
	}
}

func TestCommands_UpdateSaysWhatItDidWithComposerInSpanish(t *testing.T) {
	t.Parallel()

	h, site := composerFolder(t)
	installedComposer(t, h, "2.10.1")

	got := runCommand(t, "es", updatingService(t, h, site), "update")
	if line := "2.10.1 → 2.11.4 ACTUALIZADA LISTO 1 actualización instalada."; got.code != 0 || !strings.Contains(collapsed(got.stdout), line) {
		t.Errorf("phpv update in Spanish = %+v, want exit 0 and %q on stdout", got, line)
	}
}

func TestCommands_UpdateHoldsWhatItDidWithComposerInTheJSONResult(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		args  []string
		setup func(t *testing.T, h home.Home, site *composertest.Server)
		want  map[string]any
	}{
		{name: "absent", want: map[string]any{"outcome": "absent", "from": "", "to": ""}},
		{name: "skipped", args: []string{"8.5"}, want: map[string]any{"outcome": "skipped", "from": "", "to": ""},
			setup: func(t *testing.T, h home.Home, _ *composertest.Server) { t.Helper(); installedComposer(t, h, "2.10.1") }},
		{name: "up_to_date", want: map[string]any{"outcome": "up_to_date", "from": "2.11.4", "to": "2.11.4"},
			setup: func(t *testing.T, h home.Home, _ *composertest.Server) { t.Helper(); installedComposer(t, h, "2.11.4") }},
		{name: "updated", want: map[string]any{"outcome": "updated", "from": "2.10.1", "to": "2.11.4"},
			setup: func(t *testing.T, h home.Home, _ *composertest.Server) { t.Helper(); installedComposer(t, h, "2.10.1") }},
		{name: "updated_in_the_lts_line", want: map[string]any{"outcome": "updated", "from": "2.2.30", "to": "2.2.34"},
			setup: func(t *testing.T, h home.Home, _ *composertest.Server) { t.Helper(); installedComposer(t, h, "2.2.30") }},
		{name: "a_preview_newer_than_stable_stays", want: map[string]any{"outcome": "up_to_date", "from": "2.12.0-RC1", "to": "2.11.4"},
			setup: func(t *testing.T, h home.Home, _ *composertest.Server) {
				t.Helper()
				installedComposer(t, h, "2.12.0-RC1")
			}},
		// The file of the newest release, which the fake PHP cannot run: only
		// its SHA-256 shows that it is the target.
		{name: "unknown_version_that_is_the_target", want: map[string]any{"outcome": "up_to_date", "from": "2.11.4", "to": "2.11.4"},
			setup: func(t *testing.T, h home.Home, _ *composertest.Server) {
				t.Helper()
				writePhar(t, h, string(composertest.Release{Version: "2.11.4"}.Content()))
			}},
		{name: "updated_from_an_unknown_version", want: map[string]any{"outcome": "updated", "from": "", "to": "2.11.4"},
			setup: func(t *testing.T, h home.Home, _ *composertest.Server) { t.Helper(); writePhar(t, h, "unreadable") }},
		{name: "failed", want: map[string]any{"outcome": "failed", "from": "", "to": ""},
			setup: func(t *testing.T, h home.Home, site *composertest.Server) {
				t.Helper()
				installedComposer(t, h, "2.10.1")
				site.Fail("/versions", composertest.ServerError)
			}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, site := composerFolder(t)
			if tc.setup != nil {
				tc.setup(t, h, site)
			}

			args := append([]string{"update", "--json"}, tc.args...)
			got := runCommand(t, i18n.English, updatingService(t, h, site), args...)

			document, ok := decodeJSON(t, got).(map[string]any)
			if !ok || got.code != 0 || got.stderr != "" {
				t.Fatalf("phpv %q = %+v, want one JSON object and nothing on stderr", args, got)
			}

			if diff := cmp.Diff(tc.want, document["composer"]); diff != "" {
				t.Errorf("phpv %q composer (-want +got):\n%s", args, diff)
			}
		})
	}
}
