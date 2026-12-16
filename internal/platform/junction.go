package platform

import (
	"fmt"
	"os"
	"path/filepath"
)

// NotJunctionError reports a link path that holds something SetJunction
// never replaces: a folder that holds something, a file or, on Windows, a
// symbolic link. ReadJunction reports an empty folder with it too.
type NotJunctionError struct {
	Path string
}

// Error names the path.
func (e *NotJunctionError) Error() string {
	return e.Path + " is not a junction"
}

// checkJunctionTarget returns an error unless target is the absolute path
// of an existing folder: a junction stores an absolute path, and one to a
// file or to nothing leaves no folder to reach.
func checkJunctionTarget(target string) error {
	if !filepath.IsAbs(target) {
		return fmt.Errorf("target %s is not an absolute path", target)
	}

	info, err := os.Stat(target)
	if err != nil {
		return err
	}

	if !info.IsDir() {
		return fmt.Errorf("target %s is not a folder", target)
	}

	return nil
}

// JunctionUnsupportedError reports a folder on a volume that cannot hold
// junctions, like an exFAT or FAT32 drive or a network drive.
type JunctionUnsupportedError struct {
	// Folder is the folder that was checked.
	Folder string
}

// Error names the folder.
func (e *JunctionUnsupportedError) Error() string {
	return e.Folder + " is on a volume that cannot hold junctions"
}
