//go:build !windows

package platform

import "testing"

func TestCheckJunctionVolume_AcceptsEveryFolderOutsideWindows(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	for _, folder := range []string{dir, dir + "/not/made/yet"} {
		if err := CheckJunctionVolume(folder); err != nil {
			t.Errorf("CheckJunctionVolume(%q) error = %v, want nil", folder, err)
		}
	}
}
