package versions

import (
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// upToDate is what phpv update prints for the PHP of composerFolder.
const upToDate = "PHP 8.5 is up to date: 8.5.13.\n"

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
		name   string
		setup  func(t *testing.T, h home.Home, site *composertest.Server)
		stdout string
		stderr func(site *composertest.Server) string
	}{
		{name: "absent", setup: func(*testing.T, home.Home, *composertest.Server) {}},
		{name: "up_to_date", setup: func(t *testing.T, h home.Home, _ *composertest.Server) {
			t.Helper()
			installedComposer(t, h, "2.11.4")
		}, stdout: "Composer 2.11.4 is up to date.\n"},
		{name: "updated", setup: func(t *testing.T, h home.Home, _ *composertest.Server) {
			t.Helper()
			installedComposer(t, h, "2.10.1")
		}, stdout: "Updated Composer from 2.10.1 to 2.11.4.\n",
			stderr: func(site *composertest.Server) string { return composerDownloading(site, "2.11.4") }},
		{name: "replaced", setup: func(t *testing.T, h home.Home, _ *composertest.Server) {
			t.Helper()
			writePhar(t, h, "a phar of a version that phpv cannot read")
		}, stdout: "Replaced composer.phar, whose version phpv could not read, with Composer 2.11.4.\n",
			stderr: func(site *composertest.Server) string { return composerDownloading(site, "2.11.4") }},
		{name: "failed", setup: func(t *testing.T, h home.Home, site *composertest.Server) {
			t.Helper()
			installedComposer(t, h, "2.10.1")
			site.Fail("/versions", composertest.ServerError)
		}, stderr: func(site *composertest.Server) string {
			return consoletest.Explained("Could not download "+site.URL+"/versions") +
				"phpv left Composer as it was. Run phpv composer update to try again.\n"
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, site := composerFolder(t)
			tc.setup(t, h, site)

			want := commandRun{stdout: upToDate + tc.stdout}
			if tc.stderr != nil {
				want.stderr = tc.stderr(site)
			}

			if got := runCommand(t, i18n.English, updatingService(t, h, site), "update"); got != want {
				t.Errorf("phpv update = %+v, want %+v", got, want)
			}
		})
	}
}

func TestCommands_UpdateOfOneVersionLeavesComposerAlone(t *testing.T) {
	t.Parallel()

	h, site := composerFolder(t)
	installedComposer(t, h, "2.10.1")

	got := runCommand(t, i18n.English, updatingService(t, h, site), "update", "8.5")
	if want := (commandRun{stdout: upToDate}); got != want || len(site.Requests()) != 0 {
		t.Errorf("phpv update 8.5 = %+v, %d requests to getcomposer.org, want %+v and none", got, len(site.Requests()), want)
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
	want := commandRun{
		stdout: "PHP 8.5 está al día: 8.5.13.\nComposer actualizado de 2.10.1 a 2.11.4.\n",
		stderr: "Descargando " + site.URL + "/download/2.11.4/composer.phar.\n",
	}

	if got != want {
		t.Errorf("phpv update in Spanish = %+v, want %+v", got, want)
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
