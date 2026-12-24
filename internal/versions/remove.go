package versions

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"github.com/joalvm/phpv/internal/home"
)

// uninstallResult is what phpv uninstall did, as phpv uninstall --json
// prints it.
type uninstallResult struct {
	Minor string `json:"minor"`

	// Removed reports that the files of the version are gone. When a
	// program still uses them, the version is uninstalled all the same, and
	// a later run removes them.
	Removed bool `json:"removed"`

	// aside is the folder that a later run removes, when Removed is
	// false, and layerKept tells that the version has a layer file, which
	// stays. Only the text output tells them.
	aside     string
	layerKept bool
}

// uninstall removes minor, as phpv uninstall says, with the lock of the
// phpv folder held all along: earlier runs are cleaned, then it must be
// installed or damaged and not active, and its folder is set aside and
// removed. When Windows does not let phpv move the folder, it returns a
// *home.InUseError and changes nothing. The layer of the version stays,
// so installing it again uses it.
func (s *Service) uninstall(ctx context.Context, minor string) (result uninstallResult, err error) {
	if _, err := s.home.VersionPath(minor); err != nil {
		return uninstallResult{}, err
	}

	lock, err := s.home.Lock(ctx)
	if err != nil {
		return uninstallResult{}, err
	}

	defer func() { err = errors.Join(err, lock.Release()) }()

	if _, err := s.home.Clean(); err != nil {
		return uninstallResult{}, err
	}

	if err := s.CheckRemovable(minor); err != nil {
		return uninstallResult{}, err
	}

	// An old patch that an update set aside while a program ran from it
	// would come back on the next clean-up once the version is gone.
	if err := s.home.RetirePrevious(minor); err != nil {
		return uninstallResult{}, err
	}

	result, err = s.discard(minor)
	if err != nil {
		return uninstallResult{}, err
	}

	result.layerKept, err = s.hasLayer(minor)
	if err != nil {
		return uninstallResult{}, err
	}

	return result, nil
}

// discard sets the folder of minor aside and removes it. A damaged version
// can lack its folder: what it had is then in the .prev- folders that
// RetirePrevious retired, which the next clean-up removes.
func (s *Service) discard(minor string) (uninstallResult, error) {
	aside, err := s.home.SetAside(minor)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := s.home.Clean(); err != nil {
			return uninstallResult{}, err
		}

		return uninstallResult{Minor: minor, Removed: true}, nil
	}

	if err != nil {
		return uninstallResult{}, err
	}

	result := uninstallResult{Minor: minor, Removed: aside.Remove()}
	if !result.Removed {
		result.aside = aside.Path()
	}

	return result, nil
}

// hasLayer reports whether minor has a layer file, which uninstall keeps.
func (s *Service) hasLayer(minor string) (bool, error) {
	path, err := s.home.LayerPath(minor)
	if err != nil {
		return false, err
	}

	return isFile(path), nil
}

// isFile reports whether path is a file, through any link.
func isFile(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.Mode().IsRegular()
}

// CheckRemovable returns an error unless minor is installed or damaged and
// is not the active version, as phpv uninstall, step 1, says.
func (s *Service) CheckRemovable(minor string) error {
	if err := s.checkHeld(minor); err != nil {
		return err
	}

	// A damaged version that current points at is still the active one.
	active, err := s.activeMinor()

	switch {
	case err == nil && active == minor:
		return &activeVersionError{minor: minor}
	case err == nil, errors.Is(err, errNoActiveVersion):
		return nil
	default:
		return err
	}
}

// checkHeld returns an error when minor is neither installed nor damaged, so
// there is nothing to remove.
func (s *Service) checkHeld(minor string) error {
	installed, err := s.isInstalled(minor)
	if err != nil || installed {
		return err
	}

	err = s.home.CheckDamaged(minor)
	if _, damaged := errors.AsType[*home.DamagedError](err); damaged {
		return nil
	}

	if err != nil {
		return err
	}

	return &notInstalledError{minor: minor, removing: true}
}
