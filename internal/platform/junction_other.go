//go:build !windows

package platform

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// SetJunction points the symbolic link link at target, the absolute path
// of an existing folder. Only Windows has junctions: elsewhere a symbolic
// link plays their part, so the portable tests run on every system. A
// missing link is created. An existing symbolic link is switched by
// renaming a new link over it, so link never goes missing. An empty folder
// gives its place to the link. When link is a folder that holds something or
// a file, SetJunction returns a *NotJunctionError and touches nothing.
func SetJunction(link, target string) error {
	if err := checkJunctionTarget(target); err != nil {
		return fmt.Errorf("set the junction %s: %w", link, err)
	}

	if err := setSymlink(link, filepath.Clean(target)); err != nil {
		return fmt.Errorf("set the junction %s: %w", link, err)
	}

	return nil
}

// ReadJunction returns the target of the symbolic link link. A missing
// link is an error that matches fs.ErrNotExist, and anything but a
// symbolic link is a *NotJunctionError.
func ReadJunction(link string) (string, error) {
	info, err := os.Lstat(link)
	if err != nil {
		return "", fmt.Errorf("read the junction %s: %w", link, err)
	}

	if info.Mode()&fs.ModeSymlink == 0 {
		return "", fmt.Errorf("read the junction %s: %w", link, &NotJunctionError{Path: link})
	}

	target, err := os.Readlink(link)
	if err != nil {
		return "", fmt.Errorf("read the junction %s: %w", link, err)
	}

	return target, nil
}

// setSymlink creates link, or switches it when it is a symbolic link or an
// empty folder.
func setSymlink(link, target string) error {
	info, err := os.Lstat(link)
	if errors.Is(err, fs.ErrNotExist) {
		return os.Symlink(target, link)
	}

	if err != nil {
		return err
	}

	if info.Mode()&fs.ModeSymlink == 0 {
		// The system refuses to remove a folder that holds something.
		if !info.IsDir() || os.Remove(link) != nil {
			return &NotJunctionError{Path: link}
		}
	}

	// rename replaces the old link in one step, where removing it first
	// would leave a moment with no link at all.
	next := link + ".new-" + rand.Text()
	if err := os.Symlink(target, next); err != nil {
		return err
	}

	if err := os.Rename(next, link); err != nil {
		return errors.Join(err, os.Remove(next))
	}

	return nil
}
