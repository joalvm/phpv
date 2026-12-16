package phpini

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestSetExtensions_AVersionThatKeptItsPHPIniIsNotWritten(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	// PHP at startup opens php.ini without delete sharing, and Windows
	// refuses to replace a file open that way.
	platformtest.HoldOpen(t, iniPath(t, h, "8.4"))

	got, err := s.SetExtensions(t.Context(), extensionRequest(ExtensionOn, "", "gd"))

	if renameErr, ok := errors.AsType[*RenameError](err); !ok || len(renameErr.Versions) != 1 || renameErr.Versions[0] != "8.4" {
		t.Fatalf("SetExtensions(enable gd) error = %v, want a *RenameError of 8.4", err)
	}

	want := []RegeneratedVersion{
		{Version: "8.4", Written: false, Skipped: []string{}},
		{Version: "8.5", Written: true, Skipped: []string{}},
	}
	if diff := cmp.Diff(want, got.Versions); diff != "" {
		t.Errorf("SetExtensions(enable gd) versions (-want +got):\n%s", diff)
	}
}
