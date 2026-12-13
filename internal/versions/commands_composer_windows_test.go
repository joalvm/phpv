package versions

import (
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
)

func TestCommands_UpdateEndsWithOneWhenAVersionKeepsItsPatchWhateverComposerDid(t *testing.T) {
	t.Parallel()

	release := composertest.Release{Version: "2.11.4"}

	tests := []struct {
		name    string
		setup   func(t *testing.T, h home.Home, site *composertest.Server)
		outcome string
	}{
		{name: "absent", outcome: "absent"},
		{name: "up_to_date", outcome: "up_to_date", setup: func(t *testing.T, h home.Home, _ *composertest.Server) {
			t.Helper()
			writePhar(t, h, string(release.Content()))
		}},
		{name: "updated", outcome: "updated", setup: func(t *testing.T, h home.Home, _ *composertest.Server) {
			t.Helper()
			writePhar(t, h, "unreadable")
		}},
		{name: "failed", outcome: "failed", setup: func(t *testing.T, h home.Home, site *composertest.Server) {
			t.Helper()
			writePhar(t, h, "unreadable")
			site.Fail("/versions", composertest.ServerError)
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, _, php := outdatedFolder(t, latestBuilds(t)...)
			site := composertest.NewServer(t, release)
			openTerminal(t, filepath.Join(h.VersionsDir(), "8.5"))

			if tc.setup != nil {
				tc.setup(t, h, site)
			}

			opts := composerOptions(h, site)
			opts.Sources = phpbuild.Sources{Downloads: php.URL}

			got := runCommand(t, i18n.English, serviceOf(h, opts), "update", "--json")

			document, ok := decodeJSON(t, got).(map[string]any)
			if !ok || got.code != 1 || got.stderr != "" {
				t.Fatalf("phpv update --json with 8.5 held = %+v, want exit 1 and one JSON object", got)
			}

			if composer, _ := document["composer"].(map[string]any); composer["outcome"] != tc.outcome {
				t.Errorf("phpv update --json with 8.5 held: composer = %v, want the outcome %q", document["composer"], tc.outcome)
			}
		})
	}
}
