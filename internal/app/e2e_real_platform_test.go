//go:build e2e && windows

// The real end-to-end test of what phpv sync says of each requirement of the
// platform, against what composer install answers, which runs in e2e-real.yml
// with the rest:
//
//	go test -tags e2e -count=1 -run '^TestRealPHP_SyncAnswers' ./internal/app

package app_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// verdict is what composer install, or phpv sync, says of a project.
type verdict struct {
	Install, Run bool
}

// verdictOfSync returns what the document of phpv sync --check --json says of
// the requirements of a project: that composer install accepts all of them,
// and that PHP meets all of them.
func verdictOfSync(t *testing.T, got run) verdict {
	t.Helper()

	var document struct {
		Requirements []struct {
			Package string `json:"package"`
			Install *bool  `json:"install"`
			Run     *bool  `json:"run"`
		} `json:"requirements"`
	}

	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || got.code > 1 || len(document.Requirements) == 0 {
		t.Fatalf("phpv sync --check --json = exit %d, stdout %q, stderr %q, want exit 0 or 1 and a document with requirements: %v",
			got.code, got.stdout, got.stderr, err)
	}

	said := verdict{Install: true, Run: true}

	for _, check := range document.Requirements {
		if check.Install == nil || check.Run == nil {
			t.Fatalf("phpv sync --check --json does not know %s: %s", check.Package, got.stdout)
		}

		said.Install = said.Install && *check.Install
		said.Run = said.Run && *check.Run
	}

	return said
}

// TestRealPHP_SyncAnswersAsComposerInstall does not call t.Parallel: it
// installs a real PHP, so it shares the folder of cached zips with the other
// real tests.
func TestRealPHP_SyncAnswersAsComposerInstall(t *testing.T) {
	root := filepath.Join(t.TempDir(), "phpv ñandú")
	writeRealLayer(t, root)

	cache := startZipCache(t)
	phpv := realPHPV(t, root, cache)
	installReal(t, phpv, root, "8.5", true)
	runJSON(t, phpv, "install", "composer")
	composer := realComposer(root)

	tests := []struct {
		name     string
		manifest string
		want     verdict
	}{
		{name: "an_extension_of_another_version", manifest: `"require": {"ext-json": "^7.4"}`},
		{
			name:     "an_extension_that_composer_is_told_is_not_there",
			manifest: `"require": {"ext-json": "*"}, "config": {"platform": {"ext-json": false}}`,
			want:     verdict{Run: true},
		},
		{
			name:     "an_extension_that_is_not_on_windows",
			manifest: `"require": {"ext-pcntl": "^6"}, "config": {"platform": {"ext-pcntl": "5.0.0"}}`,
		},
		{name: "a_php_of_require_dev", manifest: `"require-dev": {"php": "^7.4"}`},
		{
			name:     "a_simulated_php_that_composer_refuses",
			manifest: `"require": {"php": "^8.1"}, "config": {"platform": {"php": "7.4.33"}}`,
			want:     verdict{Run: true},
		},
		{
			name:     "a_simulated_php_that_composer_accepts",
			manifest: `"require": {"php": "^7.4"}, "config": {"platform": {"php": "7.4.33"}}`,
			want:     verdict{Install: true},
		},
		{
			name:     "everything_met",
			manifest: `"require": {"php": "^8.1", "ext-json": "*"}`,
			want:     verdict{Install: true, Run: true},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			// Without Packagist, Composer resolves the platform alone and reads
			// nothing from the network.
			writeFile(t, filepath.Join(project, "composer.json"),
				`{"name": "acme/app", "repositories": [{"packagist.org": false}], `+tc.manifest+`}`)

			said := verdictOfSync(t, realPHPVIn(t, root, cache, project)("sync", "--check", "--json"))
			if diff := cmp.Diff(tc.want, said); diff != "" {
				t.Errorf("what phpv sync says (-want +got):\n%s", diff)
			}

			install := composer("install", "--dry-run", "--no-ansi", "--no-interaction", "--working-dir="+project)
			if accepts := install.code == 0; accepts != said.Install {
				t.Errorf("composer install --dry-run = exit %d, stderr %q; phpv sync says that it accepts: %t",
					install.code, install.stderr, said.Install)
			}
		})
	}
}
