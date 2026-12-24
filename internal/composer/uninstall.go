package composer

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/joalvm/phpv/internal/platform"
)

// UninstallResult is the document of phpv uninstall composer, and what the
// command prints from it.
type UninstallResult struct {
	// GlobalPackages are the global packages that left with Composer, as
	// GlobalPackages names them: an empty list, never null, when there were
	// none.
	GlobalPackages []string `json:"global_packages"`

	// Kept are the names of the files of the folder of Composer that hold the
	// credentials of the user and stayed there, in alphabetical order: an empty
	// list, never null, when there were none.
	Kept []string `json:"kept"`
}

// Uninstall removes Composer, its launcher and its global packages, with the
// lock of the phpv folder held all along, after it cleans what earlier runs
// left. It keeps the files of the folder composer that hold the credentials of
// the user, and never moves them. Uninstall also removes what stayed of a
// Composer without composer.phar, and ErrNotInstalled says that there is no
// launcher and nothing in the folder but those files. It sets the rest aside,
// which Windows allows for the launcher while Composer runs from it and
// refuses while a Composer, or a global command, holds a file of the folder:
// that refusal is a *runningError, any other failure of a rename is its own
// error, and Composer stays whole either way. It then removes
// bin\.launcher-version, and what was set aside. What a process still holds
// stays for a later clean-up, which is no error: Options.Left of the Home
// hears of it. It touches no folder outside the phpv folder, and not the user
// PATH.
func (s *Service) Uninstall(ctx context.Context) (result UninstallResult, err error) {
	lock, err := s.home.Lock(ctx)
	if err != nil {
		return UninstallResult{}, err
	}

	defer func() { err = errors.Join(err, lock.Release()) }()

	return s.uninstall()
}

// uninstall is Uninstall with the lock held.
func (s *Service) uninstall() (UninstallResult, error) {
	if _, err := s.home.Clean(); err != nil {
		return UninstallResult{}, err
	}

	there, err := s.home.HasComposer()
	if err != nil {
		return UninstallResult{}, err
	}

	if !there {
		return UninstallResult{}, ErrNotInstalled
	}

	packages, err := s.GlobalPackages()
	if err != nil {
		return UninstallResult{}, err
	}

	aside, err := s.home.SetAsideComposer()
	if platform.IsBusy(err) {
		return UninstallResult{}, &runningError{err: err}
	}

	if err != nil {
		return UninstallResult{}, err
	}

	// Composer is gone from here on: a file that cannot be removed is told
	// to the user as an error, and what was set aside waits for the next
	// clean-up.
	if err := os.Remove(s.home.LauncherVersionPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return UninstallResult{}, fmt.Errorf("remove %s: %w", s.home.LauncherVersionPath(), err)
	}

	aside.Remove()

	return UninstallResult{GlobalPackages: packages, Kept: aside.Kept()}, nil
}
