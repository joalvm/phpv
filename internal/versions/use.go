package versions

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/joalvm/phpv/internal/platform"
)

// pathWarning tells whether php in the PATH is the active version, as
// phpv use --json prints it.
type pathWarning string

const (
	// pathOK is the first php in the PATH being the one in current.
	pathOK pathWarning = ""

	// phpNotInPath is a PATH with no php at all.
	phpNotInPath pathWarning = "php_not_in_path"

	// otherPHPFirst is another php before the one in current.
	otherPHPFirst pathWarning = "other_php_first"
)

// useResult is what phpv use did, as it prints it.
type useResult struct {
	Minor string `json:"minor"`

	// Patch is the patch that is active now, or empty when phpv cannot
	// read it.
	Patch string `json:"patch"`

	PathWarning pathWarning `json:"path_warning"`

	// OtherPHP is the folder of the first php in the PATH, when it is
	// not current.
	OtherPHP string `json:"other_php"`
}

// use makes minor, an installed version, the active one: it points
// current at its folder, in one step, under the lock, after it cleans
// what earlier runs left. A phpv folder on a volume that cannot hold
// junctions is a *platform.JunctionUnsupportedError, before current is
// touched. A current that is a real folder stays as it is: use returns the
// *platform.NotJunctionError. Then use checks which php.exe the PATH
// starts.
func (s *Service) use(ctx context.Context, minor string) (result useResult, err error) {
	dir, err := s.home.VersionPath(minor)
	if err != nil {
		return useResult{}, err
	}

	lock, err := s.home.Lock(ctx)
	if err != nil {
		return useResult{}, err
	}

	defer func() { err = errors.Join(err, lock.Release()) }()

	if _, err := s.home.Clean(); err != nil {
		return useResult{}, err
	}

	installed, err := s.isInstalled(minor)
	if err != nil {
		return useResult{}, err
	}

	if !installed {
		if err := s.home.CheckDamaged(minor); err != nil {
			return useResult{}, err
		}

		return useResult{}, &notInstalledError{minor: minor}
	}

	if err := s.checkVolume(s.home.Root()); err != nil {
		return useResult{}, err
	}

	if err := platform.SetJunction(s.home.CurrentPath(), dir); err != nil {
		return useResult{}, err
	}

	return s.activeResult(minor), nil
}

// activeResult returns what phpv use says of minor, the active version: its
// patch and which php.exe the PATH starts.
func (s *Service) activeResult(minor string) useResult {
	result := useResult{Minor: minor, Patch: s.patch(minor)}
	result.PathWarning, result.OtherPHP = s.checkPath()

	return result
}

// checkPath finds the first php of the PATH, as a terminal finds it, so a
// php.bat counts too, and tells whether it is the one in current. With another
// one first, it returns the folder of that one. The php.exe of a version that
// the PATH reaches through the folder of the version is another one: it stays
// first when another version becomes the active one.
func (s *Service) checkPath() (pathWarning, string) {
	found := platform.FindPrograms("php", s.getenv)

	switch {
	case len(found) == 0:
		return phpNotInPath, ""
	case !s.home.PinsVersion(found[0]) && platform.SameFile(found[0], filepath.Join(s.home.CurrentPath(), "php.exe")):
		return pathOK, ""
	default:
		return otherPHPFirst, filepath.Dir(found[0])
	}
}
