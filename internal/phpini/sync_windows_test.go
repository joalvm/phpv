package phpini

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestSyncExtensions_RunningItAgainFinishesAPHPIniThatAFailedRenameLeft(t *testing.T) {
	t.Parallel()

	both := syncBuild{dlls: []string{"gd", "redis"}}
	h, s := newSyncService(t, map[string]syncBuild{"8.4": both, "8.5": both})
	req := SyncRequest{Names: []string{"gd", "redis"}}
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	// PHP at startup opens php.ini without delete sharing, and Windows
	// refuses to replace a file open that way.
	release := platformtest.HoldOpen(t, iniPath(t, h, "8.4"))

	got, err := s.SyncExtensions(t.Context(), req)

	if renameErr, ok := errors.AsType[*RenameError](err); !ok || len(renameErr.Versions) != 1 || renameErr.Versions[0] != "8.4" {
		t.Fatalf("SyncExtensions(gd redis) with the php.ini of 8.4 held open error = %v, want a *RenameError of 8.4", err)
	}

	wantVersions := []RegeneratedVersion{
		{Version: "8.4", Written: false, Skipped: []string{}},
		{Version: "8.5", Written: true, Skipped: []string{}},
	}
	if diff := cmp.Diff(wantVersions, got.Versions); diff != "" {
		t.Errorf("SyncExtensions(gd redis) versions (-want +got):\n%s", diff)
	}

	release()

	again := syncOK(t, s, req)

	want := nothingToSync("")
	want.Unchanged = []string{"gd", "redis"}
	want.Versions = regenerated("8.4")

	if diff := cmp.Diff(want, again); diff != "" {
		t.Errorf("SyncExtensions(gd redis) once the php.ini is free (-want +got):\n%s", diff)
	}

	assertWrittenWithGD(t, iniPath(t, h, "8.4"))
}
