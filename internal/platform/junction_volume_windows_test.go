package platform

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestJunctionVolumeConstants_AreTheOnesOfWindows(t *testing.T) {
	t.Parallel()

	if fileSupportsReparsePoints != windows.FILE_SUPPORTS_REPARSE_POINTS {
		t.Errorf("fileSupportsReparsePoints = %#x, want %#x", fileSupportsReparsePoints, windows.FILE_SUPPORTS_REPARSE_POINTS)
	}

	if driveRemote != windows.DRIVE_REMOTE {
		t.Errorf("driveRemote = %d, want %d", driveRemote, windows.DRIVE_REMOTE)
	}
}

func TestCheckJunctionVolume_AcceptsTheVolumeOfTheTemporaryFolder(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	tests := []struct {
		name   string
		folder string
	}{
		{name: "an_existing_folder", folder: dir},
		{name: "a_folder_that_does_not_exist_yet", folder: filepath.Join(dir, "phpv", "versions")},
		{name: "a_folder_whose_name_has_non_ascii_letters", folder: filepath.Join(dir, "phpv ñandú")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if err := CheckJunctionVolume(tc.folder); err != nil {
				t.Errorf("CheckJunctionVolume(%q) error = %v, want nil", tc.folder, err)
			}
		})
	}
}
