//go:build e2e && windows

package app_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec"
)

// assertRemote checks phpv list --remote: the installed versions with
// their patch, and the latest patch of each, which for 7.4, out of
// support, is its last one. The zip cache has no support document, so
// every support is unknown.
func assertRemote(t *testing.T, phpv func(args ...string) run, patches map[string]string) {
	t.Helper()

	got := map[string]any{}

	entries, _ := runJSON(t, phpv, "list", "--remote")["versions"].([]any)
	for _, entry := range entries {
		fields, _ := entry.(map[string]any)
		if minor, _ := fields["minor"].(string); minor == "7.4" || minor == "8.4" || minor == "8.5" {
			got[minor] = entry
		}
	}

	want := map[string]any{
		"7.4": map[string]any{"minor": "7.4", "patch": "7.4.33", "installed_patch": patches["7.4"], "support": "unknown", "support_until": nil, "damaged": false},
		"8.4": map[string]any{"minor": "8.4", "patch": patches["8.4"], "installed_patch": patches["8.4"], "support": "unknown", "support_until": nil, "damaged": false},
		"8.5": map[string]any{"minor": "8.5", "patch": patches["8.5"], "installed_patch": patches["8.5"], "support": "unknown", "support_until": nil, "damaged": false},
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("phpv list --remote --json, its 7.4, 8.4 and 8.5 (-want +got):\n%s", diff)
	}
}

// assertUpToDate checks that phpv update finds every version at the patch
// that phpv install just put in place.
func assertUpToDate(t *testing.T, phpv func(args ...string) run, patches map[string]string) {
	t.Helper()

	got := runJSON(t, phpv, "update")

	want := map[string]any{
		"versions": []any{
			map[string]any{"minor": "7.4", "from": patches["7.4"], "to": patches["7.4"], "status": "current", "reason": "", "error": nil, "notices": []any{}, "repaired": false, "backup": nil, "aside_later": "", "source": ""},
			map[string]any{"minor": "8.4", "from": patches["8.4"], "to": patches["8.4"], "status": "current", "reason": "", "error": nil, "notices": []any{}, "repaired": false, "backup": nil, "aside_later": "", "source": ""},
			map[string]any{"minor": "8.5", "from": patches["8.5"], "to": patches["8.5"], "status": "current", "reason": "", "error": nil, "notices": []any{}, "repaired": false, "backup": nil, "aside_later": "", "source": ""},
		},

		// Every version is up to date, so nothing was staged and no PHP
		// was started: the update checks no runtime.
		"vc_runtime": map[string]any{"needed": "", "installed": "", "enough": true, "outcome": ""},
		"composer":   map[string]any{"outcome": "absent", "from": "", "to": ""},
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("phpv update --json (-want +got):\n%s", diff)
	}
}

// assertPHPReadsTheLayer runs the php.exe of a folder of PHP minor with
// its php.ini through phpexec: php -m must list each extension of the
// global layer, and PHP must read each setting as readBack says.
func assertPHPReadsTheLayer(t *testing.T, folder, minor string) {
	t.Helper()

	php := phpexec.New(filepath.Join(folder, "php.exe"))
	ini := filepath.Join(folder, "php.ini")

	modules, err := php.Modules(t.Context(), ini)
	if err != nil {
		t.Fatalf("php -m in %s: %v", folder, err)
	}

	for _, extension := range realExtensions() {
		if !slices.Contains(modules, extension) {
			t.Errorf("php -m in %s lists %v, without %s", folder, modules, extension)
		}
	}

	settings, err := php.Settings(t.Context(), ini)
	if err != nil {
		t.Fatalf("read the settings of PHP in %s: %v", folder, err)
	}

	for directive, want := range readBack(minor) {
		if got := settings[directive]; got != want {
			t.Errorf("PHP in %s reads %s as %q, want %q", folder, directive, got, want)
		}
	}
}
