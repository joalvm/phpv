package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// halfWritten returns a machine whose layers turn curl and gd on, and whose
// php.ini of 8.5 does not load gd yet, as a write that failed for 8.5 leaves
// it.
func halfWritten(t *testing.T) machine {
	t.Helper()

	both := build{dlls: []string{"curl", "gd"}}
	m := newMachine(t, "8.5", map[string]build{"8.3": both, "8.5": both})
	m.turnOn(t, "curl")

	dir, err := m.home.VersionPath("8.5")
	if err != nil {
		t.Fatalf("VersionPath(8.5) error = %v", err)
	}

	ini := filepath.Join(dir, "php.ini")

	old, err := os.ReadFile(ini)
	if err != nil {
		t.Fatalf("read the php.ini of 8.5: %v", err)
	}

	m.turnOn(t, "gd")
	writeFile(t, ini, string(old))

	return m
}

func TestSync_AnExtensionThatALatePHPIniDoesNotLoadIsPending(t *testing.T) {
	t.Parallel()

	m := halfWritten(t)
	dir := projectIn(t, "shop", composerWith("acme/shop", "", "curl", "gd"), "")

	for minor, gd := range map[string]string{"8.3": "active", "8.5": "pending"} {
		document := decoded(t, m.run(t, english(), dir, "sync", "--dry-run", "--php", minor, "--json"))

		want := []any{extension("curl", "active"), extension("gd", gd)}
		if diff := cmp.Diff(want, document["extensions"]); diff != "" {
			t.Errorf("extensions of phpv sync --dry-run --php %s (-want +got):\n%s", minor, diff)
		}
	}

	said := m.run(t, english(), dir, "sync", "--dry-run")
	if want := "Nothing changed. phpv sync turns on gd."; said.code != 0 || !strings.Contains(said.stdout, want) {
		t.Errorf("phpv sync --dry-run = %+v, want %q", said, want)
	}

	document := decoded(t, m.run(t, english(), dir, "sync", "--json"))
	want := []any{extension("curl", "active"), extension("gd", "pending")}
	if diff := cmp.Diff(want, document["extensions"]); diff != "" {
		t.Errorf("extensions of phpv sync --json (-want +got):\n%s", diff)
	}

	m = halfWritten(t)
	synced := m.run(t, english(), dir, "sync", "--yes")
	if said := "The project has everything it asks for"; synced.code != 0 || !strings.Contains(synced.stdout, said) {
		t.Errorf("phpv sync = %+v, want %q", synced, said)
	}

	if stale, err := m.ini.Stale([]string{"8.3", "8.5"}); err != nil || len(stale) > 0 {
		t.Errorf("Stale() after phpv sync = %v, %v; want none", stale, err)
	}
}
