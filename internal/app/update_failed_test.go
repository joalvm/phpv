package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

func TestUpdate_AVersionWhosePHPNeverEndsFailsWithPHPTimeoutAndTheOthersUpdate(t *testing.T) {
	t.Parallel()

	hanging := fakeBuild(t, "8.4.16", "")
	hanging.Files[phpexectest.HangFile] = nil

	m, _ := newMachine(t, map[string]string{"8.4": "8.4.15", "8.5": "8.5.12"}).serve(t, hanging, fakeBuild(t, "8.5.13", ""))
	// A staged php.exe is new, and the first start of a new program takes
	// longer than that of one that ran before.
	m.phpWait = 2 * time.Second

	message := filepath.Join(m.root, "versions", ".tmp-8.4", "php.exe") + " did not end within 2 seconds"
	hint := "Turn off what holds PHP, like a debugger that starts with every request, then run the command again"

	update := []string{"update"}
	got := m.run(update...)
	assertShows(t, update, got, 1,
		"PHP 8.4 8.4.15 FAILED", "PHP 8.5 8.5.12 → 8.5.13 UPDATED", "ERROR "+message+".", "→ "+hint, "DONE 1 update installed.")

	if got.stderr != "" {
		t.Errorf("phpv update with the new PHP of 8.4 never ending printed %q on stderr, want the error on stdout with the report", got.stderr)
	}

	// The run above updated 8.5, so this one finds it up to date.
	got = m.run("update", "--json")

	var document struct {
		Versions []any `json:"versions"`
	}

	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("phpv update --json printed %q: %v", got.stdout, err)
	}

	wantVersions := []any{
		map[string]any{
			"minor": "8.4", "from": "8.4.15", "to": "8.4.16", "status": "failed", "reason": "php_timeout",
			"error":   map[string]any{"code": "php_timeout", "message": message, "hint": hint},
			"notices": []any{}, "repaired": false, "backup": nil, "aside_later": "", "source": "",
		},
		map[string]any{
			"minor": "8.5", "from": "8.5.13", "to": "8.5.13", "status": "current", "reason": "", "error": nil,
			"notices": []any{}, "repaired": false, "backup": nil, "aside_later": "", "source": "",
		},
	}

	if diff := cmp.Diff(wantVersions, document.Versions); diff != "" || got.code != 1 || got.stderr != "" {
		t.Errorf("phpv update --json = exit %d, stderr %q, versions (-want +got):\n%s", got.code, got.stderr, diff)
	}

	patch, err := os.ReadFile(filepath.Join(m.version("8.4"), productVersionFile))
	if err != nil || string(patch) != "8.4.15" {
		t.Errorf("the patch of 8.4 after the update that failed = %q, %v, want 8.4.15", patch, err)
	}
}
