package phpini

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestMigrate_AVersionWhosePHPIniStaysHeldKeepsItAndTheNextRunFinishesIt(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	old, _ := twoPowerShellVersions(t, h)

	// PHP at startup opens php.ini without delete sharing, and Windows
	// refuses to replace a file open that way.
	release := platformtest.HoldOpen(t, iniPath(t, h, "8.4"))

	got, err := s.Migrate(t.Context())
	if renameErr, ok := errors.AsType[*RenameError](err); !ok || len(renameErr.Versions) != 1 || renameErr.Versions[0] != "8.4" {
		t.Fatalf("Migrate() with the php.ini of 8.4 held error = %v, want a *RenameError of 8.4", err)
	}

	if diff := cmp.Diff(map[string]bool{"8.4": false, "8.5": true}, writtenVersions(got)); diff != "" {
		t.Errorf("Migrate() with the php.ini of 8.4 held, written (-want +got):\n%s", diff)
	}

	if text := string(readFile(t, iniPath(t, h, "8.4"))); text != old {
		t.Errorf("php.ini of 8.4 after the failed rename = %q, want the old one", text)
	}

	release()

	again := migrateOK(t, s)
	if diff := cmp.Diff([]string{"8.4"}, importedVersions(again)); diff != "" || !again.Versions[0].Written {
		t.Errorf("Migrate() once the php.ini is free = %+v, want 8.4 alone, written", again)
	}

	assertMigratedIni(t, h, "8.4")

	if !loadsOpcache(t, h, "8.4") || len(migrateOK(t, s).Versions) != 0 {
		t.Errorf("after the second Migrate(), 8.4 must load opcache and a third run must import nothing")
	}
}

// writtenVersions returns, for each version that result imported, whether
// its php.ini was written.
func writtenVersions(result MigrateResult) map[string]bool {
	written := map[string]bool{}
	for _, version := range result.Versions {
		written[version.Version] = version.Written
	}

	return written
}
