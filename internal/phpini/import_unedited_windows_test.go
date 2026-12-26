package phpini

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestImport_ANamedVersionWhosePHPIniStaysHeldIsReportedAsNotWritten(t *testing.T) {
	t.Parallel()

	h, s, _ := staleLayerOf8_4(t)

	// PHP at startup opens php.ini without delete sharing, and Windows
	// refuses to replace a file open that way.
	release := platformtest.HoldOpen(t, iniPath(t, h, "8.4"))

	got, err := s.Import(t.Context(), ImportRequest{Version: "8.4"})
	if renameErr, ok := errors.AsType[*RenameError](err); !ok || len(renameErr.Versions) != 1 || renameErr.Versions[0] != "8.4" {
		t.Fatalf("Import(8.4) with the php.ini held error = %v, want a *RenameError of 8.4", err)
	}

	if diff := cmp.Diff(notEdited("8.4", false), got, ignoreLooked()); diff != "" {
		t.Errorf("Import(8.4) with the php.ini held (-want +got):\n%s", diff)
	}

	release()

	if diff := cmp.Diff(notEdited("8.4", true), importOK(t, s, "8.4"), ignoreLooked()); diff != "" {
		t.Errorf("Import(8.4) once the php.ini is free (-want +got):\n%s", diff)
	}
}
