//go:build e2e && windows

// The real end-to-end tests of phpv sync run it against a real PHP that
// phpv installed, like those of e2e_real_test.go, and run in e2e-real.yml
// with them:
//
//	go test -tags e2e -count=1 -run '^TestRealPHP_Sync' ./internal/app
//
// None of them calls t.Parallel: each installs a real PHP, so it shares the
// folder of cached zips with the other real tests.

package app_test

import (
	"debug/pe"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// installForSync installs the real PHP 8.5 in a phpv folder whose global
// layer turns on mbstring only, so a sync has curl to turn on, for a project
// whose composer.json requires require. It returns phpv, the phpv folder and
// the patch version that it installed.
func installForSync(t *testing.T, require string) (func(args ...string) run, string, string) {
	t.Helper()

	root := filepath.Join(t.TempDir(), "phpv ñandú")
	project := t.TempDir()

	if err := os.MkdirAll(filepath.Join(root, "config"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, "config", "global.toml"), []byte("[extensions]\nmbstring = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(project, "composer.json"), []byte(`{"name": "acme/app", "require": {`+require+`}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	phpv := realPHPVIn(t, root, startZipCache(t), project)
	patch := installReal(t, phpv, root, "8.5", true)

	return phpv, root, patch
}

func TestRealPHP_SyncTurnsOnWhatLoadsAndReportsAnExtensionWhoseDLLExportsNothing(t *testing.T) {
	phpv, root, patch := installForSync(t, `"ext-curl": "*", "ext-fileinfo": "*"`)

	// A text file exports nothing, so PHP has no fileinfo to load: phpv takes
	// it for an extension that only PECL has, and starts no PHP with it.
	dll := filepath.Join(root, "versions", "8.5", "ext", "php_fileinfo.dll")
	if err := os.WriteFile(dll, []byte("this is no DLL"), 0o600); err != nil {
		t.Fatal(err)
	}

	assertDocument(t, phpv, []string{"sync"}, map[string]any{
		"project": "acme/app",
		"php":     map[string]any{"requires": "", "platform": "", "version": patch, "meets": nil, "refused_by": []any{}},
		"extensions": []any{
			map[string]any{"name": "curl", "state": "pending", "required_by": []any{"composer.json"}},
			map[string]any{"name": "fileinfo", "state": "missing", "required_by": []any{"composer.json"}},
		},
		"layer":      "global",
		"changed":    []any{map[string]any{"kind": "extension", "name": "curl", "value": "on"}},
		"unchanged":  []any{},
		"versions":   []any{map[string]any{"version": "8.5", "written": true, "skipped": []any{}}},
		"notices":    []any{},
		"dry_run":    false,
		"built_in":   []any{},
		"needs_pecl": []any{map[string]any{"name": "fileinfo", "versions": []any{"8.5"}}},
		"not_loaded": []any{},
	})

	assertListedIn(t, root, "8.5", []string{"curl", "mbstring"}, []string{"fileinfo"})
}

func TestRealPHP_SyncLeavesOutAnExtensionThatTheRealPHPCannotLoad(t *testing.T) {
	phpv, root, _ := installForSync(t, `"ext-curl": "*", "ext-probe": "*"`)

	// A file that exports what PHP looks for, and that Windows cannot load
	// as a library, as it cannot load a DLL that needs another that is gone.
	probe := filepath.Join(root, "versions", "8.5", "ext", "php_probe.dll")
	platformtest.WritePE(t, probe, platformtest.PE{Exports: []string{"get_module"}, Machine: pe.IMAGE_FILE_MACHINE_ARM64})

	got := phpv("sync", "--json")

	var document struct {
		Changed []struct {
			Name string `json:"name"`
		} `json:"changed"`
		NotLoaded []struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			Reason  string `json:"reason"`
		} `json:"not_loaded"`
	}

	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || got.code != 1 || got.stderr != "" {
		t.Fatalf("phpv sync --json = exit %d, stdout %q, stderr %q, want exit 1, a JSON object and nothing on stderr: %v",
			got.code, got.stdout, got.stderr, err)
	}

	if len(document.Changed) != 1 || document.Changed[0].Name != "curl" {
		t.Errorf("phpv sync --json changed %+v, want only curl", document.Changed)
	}

	if len(document.NotLoaded) != 1 {
		t.Fatalf("phpv sync --json not_loaded = %+v, want probe in 8.5", document.NotLoaded)
	}

	left := document.NotLoaded[0]
	if left.Name != "probe" || left.Version != "8.5" || !strings.Contains(left.Reason, "Unable to load dynamic library 'php_probe.dll'") {
		t.Errorf("phpv sync --json not_loaded = %+v, want probe in 8.5, with the line of PHP for php_probe.dll", left)
	}

	t.Logf("the line of the real PHP: %s", left.Reason)

	assertListedIn(t, root, "8.5", []string{"curl", "mbstring"}, []string{"probe"})
}
