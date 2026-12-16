package home

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/joalvm/phpv/internal/platform"
)

// Staging is the folder where install and update fill a version before it
// takes its place: versions\.tmp-<minor>, with the zip of its build beside
// it. No command sees it as a version until Commit renames it.
type Staging struct {
	dir     string
	zip     string
	version string

	// home renames the folder, so Commit waits the busy wait of the Home
	// that made the Staging.
	home Home
}

// NewStaging prepares the staging folder of a minor version, like 8.5: it
// removes the staging folder and zip that an interrupted run left for that
// version, then creates the staging folder, and versions when it is
// missing.
func (h Home) NewStaging(minor string) (Staging, error) {
	version, err := h.VersionPath(minor)
	if err != nil {
		return Staging{}, err
	}

	staging := Staging{
		dir:     filepath.Join(h.VersionsDir(), ".tmp-"+minor),
		zip:     filepath.Join(h.VersionsDir(), ".tmp-"+minor+".zip"),
		version: version,
		home:    h,
	}

	if err := staging.Discard(); err != nil {
		return Staging{}, err
	}

	if err := os.MkdirAll(staging.dir, 0o750); err != nil {
		return Staging{}, fmt.Errorf("create the staging folder %s: %w", staging.dir, err)
	}

	return staging, nil
}

// Dir returns the staging folder, where the build is extracted.
func (s Staging) Dir() string {
	return s.dir
}

// ZipPath returns the path where the zip of the build is downloaded.
func (s Staging) ZipPath() string {
	return s.zip
}

// Commit puts the staged version in place: it deletes the zip, then renames
// the staging folder to versions\<minor> in one step. When Windows refuses
// the rename, as when a terminal has its current folder inside the staging
// folder, Commit tries again as Rename does, then returns a
// *StagingInUseError. When anything is at versions\<minor> already, Commit
// changes nothing and returns an error that names it and matches
// fs.ErrExist.
func (s Staging) Commit() error {
	if err := checkMissing(s.version); err != nil {
		return fmt.Errorf("put the staging folder %s in place: %w", s.dir, err)
	}

	if err := os.RemoveAll(s.zip); err != nil {
		return fmt.Errorf("remove the zip %s: %w", s.zip, err)
	}

	err := s.home.Rename(s.dir, s.version)
	if platform.IsBusy(err) {
		return &StagingInUseError{Version: filepath.Base(s.version), Err: err}
	}

	if err != nil {
		return fmt.Errorf("put the staging folder %s in place: %w", s.dir, err)
	}

	return nil
}

// Discard removes the staging folder and its zip, whatever they hold. What
// is missing already is no error.
func (s Staging) Discard() error {
	if err := errors.Join(os.RemoveAll(s.dir), os.RemoveAll(s.zip)); err != nil {
		return fmt.Errorf("remove the staging folder %s: %w", s.dir, err)
	}

	return nil
}

// checkMissing returns nil when nothing is at path, and an error that
// matches fs.ErrExist when something is. Rename cannot be trusted with
// that check: on Linux and macOS it replaces an empty folder.
func checkMissing(path string) error {
	_, err := os.Lstat(path)
	if err == nil {
		return &fs.PathError{Op: "rename", Path: path, Err: fs.ErrExist}
	}

	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}
