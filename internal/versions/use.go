package versions

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/joalvm/phpv/internal/platform"
)

// pathWarning tells whether php in the PATH is the active version, as
// phpv use --json prints it.
type pathWarning string

const (
	// pathOK is the first php.exe in the PATH being the one in current.
	pathOK pathWarning = ""

	// phpNotInPath is a PATH with no php.exe at all.
	phpNotInPath pathWarning = "php_not_in_path"

	// otherPHPFirst is another php.exe before the one in current.
	otherPHPFirst pathWarning = "other_php_first"
)

// useResult is what phpv use did, as it prints it.
type useResult struct {
	Minor string `json:"minor"`

	// Patch is the patch that is active now, or empty when phpv cannot
	// read it.
	Patch string `json:"patch"`

	PathWarning pathWarning `json:"path_warning"`

	// OtherPHP is the folder of the first php.exe in the PATH, when it is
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

// checkPath finds the first php.exe in the PATH, the one a terminal runs,
// and tells whether it is the one in current. With another one first, it
// returns its folder as the PATH names it. Windows compares paths without
// case, so the folders compare that way.
func (s *Service) checkPath() (pathWarning, string) {
	current := filepath.Clean(s.home.CurrentPath())

	for _, dir := range filepath.SplitList(s.searchPath) {
		if dir == "" || !isFile(filepath.Join(dir, "php.exe")) {
			continue
		}

		if strings.EqualFold(filepath.Clean(dir), current) {
			return pathOK, ""
		}

		return otherPHPFirst, dir
	}

	return phpNotInPath, ""
}

// isFile reports whether path is a file, through any link.
func isFile(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.Mode().IsRegular()
}
