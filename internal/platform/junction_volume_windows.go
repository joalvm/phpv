package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// CheckJunctionVolume returns a *JunctionUnsupportedError for dir when its
// volume cannot hold a junction: it lacks the flag
// FILE_SUPPORTS_REPARSE_POINTS, as exFAT and FAT32 do, or it is a drive of
// type DRIVE_REMOTE, a network drive. dir may not exist yet: the volume
// is the one of its nearest folder that exists.
func CheckJunctionVolume(dir string) error {
	existing, err := nearestExisting(dir)
	if err != nil {
		return fmt.Errorf("find the volume of %s: %w", dir, err)
	}

	flags, driveType, err := volumeOf(existing)
	if err != nil {
		return fmt.Errorf("read the volume of %s: %w", dir, err)
	}

	if !junctionsSupported(flags, driveType) {
		return &JunctionUnsupportedError{Folder: dir}
	}

	return nil
}

// nearestExisting returns dir, or the first of its parents that exists.
func nearestExisting(dir string) (string, error) {
	for {
		_, err := os.Stat(dir)
		if err == nil {
			return dir, nil
		}

		parent := filepath.Dir(dir)
		if !errors.Is(err, fs.ErrNotExist) || parent == dir {
			return "", err
		}

		dir = parent
	}
}

// volumeOf returns the file system flags and the drive type of the volume
// that holds path, an existing path.
func volumeOf(path string) (flags, driveType uint32, err error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, err
	}

	root := make([]uint16, max(windows.MAX_PATH, len(path))+1)
	if err := windows.GetVolumePathName(name, &root[0], uint32(len(root))); err != nil {
		return 0, 0, err
	}

	if err := windows.GetVolumeInformation(&root[0], nil, 0, nil, nil, &flags, nil, 0); err != nil {
		return 0, 0, err
	}

	return flags, windows.GetDriveType(&root[0]), nil
}
