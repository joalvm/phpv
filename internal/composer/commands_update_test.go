package composer

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/i18n"
)

func TestCommands_UpdatePrintsItsDocumentWithJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		installed string
		want      func(path string) map[string]any
	}{
		{
			name: "replaced", installed: "2.10.0",
			want: func(path string) map[string]any {
				return map[string]any{"from": "2.10.0", "to": "2.11.4", "updated": true, "path": path}
			},
		},
		{
			name: "up_to_date", installed: "2.11.4",
			want: func(path string) map[string]any {
				return map[string]any{"from": "2.11.4", "to": "2.11.4", "updated": false, "path": path}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := composertest.NewServer(t, stableReleases()...)
			h := newHome(t)

			linkPHP(t, h, "")
			writeScriptPhar(t, h, versionLines(tc.installed)...)

			got := runCommand(t, i18n.English, serviceOf(h, server.URL), "composer", "update", "--json")

			if diff := cmp.Diff(tc.want(h.ComposerPharPath()), decodeJSON(t, got)); diff != "" || got.stderr != "" || got.code != 0 {
				t.Errorf("phpv composer update --json = exit %d, stderr %q, (-want +got):\n%s", got.code, got.stderr, diff)
			}
		})
	}
}

func TestCommands_UpdatePrintsTheStepOfTheDownloadAndTheVersionItInstalled(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)

	assertLooks(t, func(t *testing.T) func() (*Service, error) {
		t.Helper()

		h := newHome(t)

		linkPHP(t, h, "")
		writeScriptPhar(t, h, versionLines("2.10.0")...)

		return serviceOf(h, server.URL)
	}, "composer", "update")
}

func TestCommands_UpdateOfTheNewestReleaseOrOfAPharItCannotReadSaysSoInOneLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		lines []string
		want  string
	}{
		{name: "up_to_date", lines: versionLines("2.11.4"), want: "DONE Composer 2.11.4 is up to date."},
		{name: "unknown_version", lines: nil, want: "DONE composer.phar, whose version phpv could not read, is now Composer 2.11.4."},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := composertest.NewServer(t, stableReleases()...)
			h := newHome(t)

			linkPHP(t, h, "")
			writeScriptPhar(t, h, tc.lines...)

			got := runCommand(t, i18n.English, serviceOf(h, server.URL), "composer", "update")
			if got.code != 0 || got.stderr != "" || !strings.HasSuffix(collapsed(got.stdout), tc.want) {
				t.Errorf("phpv composer update = %+v, want exit 0 and a stdout that ends with %q", got, tc.want)
			}
		})
	}
}

func TestCommands_UpdateStopsWithoutComposerPharAndNamesInstall(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)
	service := serviceOf(newHome(t), server.URL)

	english := runCommand(t, i18n.English, service, "composer", "update", "--json")
	got := decodeError(t, english)

	if got.Code != "composer_not_installed" || english.code != 1 || !strings.Contains(got.Hint, "phpv composer install") {
		t.Errorf("phpv composer update --json = exit %d, error %+v, want exit 1, code composer_not_installed, and a hint that names phpv composer install", english.code, got)
	}

	spanish := runCommand(t, "es", service, "composer", "update")
	if spanish.code != 1 || spanish.stdout != "" || !strings.Contains(spanish.stderr, "phpv composer install") || strings.Contains(spanish.stderr, got.Message) {
		t.Errorf("phpv composer update in Spanish = exit %d, stdout %q, stderr %q, want exit 1 and the hint in Spanish", spanish.code, spanish.stdout, spanish.stderr)
	}

	assertTexts(t, "composer_not_installed", got.Message, got.Hint, spanish.stderr)

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("the server got %v, want no request: there is nothing to update", requests)
	}
}

func TestCommands_UpdateNamesTheDownloadThatFailed(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)
	server.Fail("/versions", composertest.ServerError)

	h := newHome(t)

	linkPHP(t, h, "")
	writeScriptPhar(t, h, versionLines("2.10.0")...)

	service := serviceOf(h, server.URL)
	english := runCommand(t, i18n.English, service, "composer", "update", "--json")
	got := decodeError(t, english)

	if got.Code != "download_failed" || english.code != 1 || !strings.Contains(got.Message, server.URL+"/versions") {
		t.Errorf("phpv composer update --json = exit %d, error %+v, want exit 1, code download_failed, and the URL of the list", english.code, got)
	}
}

func TestCommands_UpdateTakesNoArgument(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)
	service := serviceOf(newHome(t), server.URL)

	got := runCommand(t, i18n.English, service, "composer", "update", "2.2", "--json")
	if body := decodeError(t, got); got.code != 2 || body.Code != "usage" || body.Hint == "" {
		t.Errorf("phpv composer update 2.2 = exit %d, error %+v, want exit 2 and code usage", got.code, body)
	}

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("the server got %v, want no request: a bad usage does no work", requests)
	}
}

func TestCommands_UpdateStopsWhenThePhpvFolderIsUnknown(t *testing.T) {
	t.Parallel()

	service := func() (*Service, error) { return nil, errors.New("no phpv folder") }

	if got := runCommand(t, i18n.English, service, "composer", "update"); got.code != 1 || got.stdout != "" {
		t.Errorf("phpv composer update without a phpv folder = exit %d, stdout %q, want exit 1 and nothing on stdout", got.code, got.stdout)
	}
}
