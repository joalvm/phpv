package composer

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/joalvm/phpv/internal/buildinfo"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/platform"
)

// CopyLauncher copies the phpv binary at exe to bin\composer.exe, beside
// it, and writes version in bin\.launcher-version. The copy is written
// under a temporary name and renamed over composer.exe in one step, so a
// reader finds the old launcher or the new one, never half of either. It
// copies nothing, and returns false, when the version file already holds
// version and the copy has the size of exe. When Windows refuses the
// rename, because Composer runs from composer.exe, the old copy and its
// version file stay in place and the error is a *launcherInUseError.
func (s *Service) CopyLauncher(exe, version string) (bool, error) {
	current, err := s.launcherMatches(exe, version)
	if err != nil || current {
		return false, err
	}

	// phpv setup copies the launcher before any command takes the lock,
	// so the phpv folder may not exist yet.
	if err := s.home.CreateRoot(); err != nil {
		return false, err
	}

	if err := os.MkdirAll(s.home.BinDir(), 0o750); err != nil {
		return false, fmt.Errorf("create %s: %w", s.home.BinDir(), err)
	}

	if err := s.copyBinary(exe); err != nil {
		return false, err
	}

	if err := s.home.WriteFile(s.home.LauncherVersionPath(), []byte(version)); err != nil {
		return false, err
	}

	return true, nil
}

// copyMissingLauncher gives composer its launcher once composer.phar is in
// place: it copies the phpv binary of WithLauncher as CopyLauncher does when
// bin\composer.exe does not exist. An existing copy stays as it is, stale or
// not, since only RefreshLauncher replaces it. A Service without a binary
// copies nothing. The caller holds the lock.
func (s *Service) copyMissingLauncher() error {
	if s.phpvExe == "" {
		return nil
	}

	there, err := exists(s.home.LauncherPath())
	if err != nil || there {
		return err
	}

	_, err = s.CopyLauncher(s.phpvExe, s.phpvVersion)

	return err
}

// RefreshLauncher brings the copy of the launcher to version, the version
// of the phpv binary at exe, when a command runs. It does nothing, and
// returns false, when bin\composer.exe does not exist, when version is no
// release, that is not exactly vMAJOR.MINOR.PATCH, or when the version file
// holds version already. Otherwise it copies as CopyLauncher does, unless a
// Composer runs from the old copy: that can last minutes, as composer
// install does, so the error is a *launcherInUseError at once, with no copy
// and no busy wait for each command that runs meanwhile. It takes no lock
// of the phpv folder: a copy is one rename, which a parallel run repeats
// with the same result.
func (s *Service) RefreshLauncher(exe, version string) (bool, error) {
	if !buildinfo.IsRelease(version) {
		return false, nil
	}

	state, err := s.LauncherState(version)
	if err != nil || !state.Stale {
		return false, err
	}

	if err := s.checkLauncherFree(); err != nil {
		return false, err
	}

	return s.CopyLauncher(exe, version)
}

// checkLauncherFree returns a *launcherInUseError when a program runs from
// composer.exe, or holds it: no system opens the file of a program that
// runs for writing. It writes nothing.
func (s *Service) checkLauncherFree() error {
	path := s.home.LauncherPath()
	if home.IsReadOnly(path) {
		return fmt.Errorf("refresh %s: %w", path, &home.ReadOnlyError{Path: path})
	}

	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return &launcherInUseError{path: path, err: err}
	}

	return file.Close()
}

// launcherMatches reports whether the copy is the one of version: its
// version file holds version and its size is the size of exe.
func (s *Service) launcherMatches(exe, version string) (bool, error) {
	held, err := s.launcherVersion()
	if err != nil || held != version {
		return false, err
	}

	want, err := os.Stat(exe)
	if err != nil {
		return false, fmt.Errorf("look for %s: %w", exe, err)
	}

	got, err := os.Stat(s.home.LauncherPath())
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("look for %s: %w", s.home.LauncherPath(), err)
	}

	return got.Size() == want.Size(), nil
}

// launcherVersion returns the content of the version file, and "" when the
// file does not exist.
func (s *Service) launcherVersion() (string, error) {
	data, err := os.ReadFile(s.home.LauncherVersionPath())
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf("read %s: %w", s.home.LauncherVersionPath(), err)
	}

	return string(data), nil
}

// copyBinary writes the file at exe next to composer.exe under a temporary
// name, which Clean removes when a run leaves it behind, and renames it
// over composer.exe.
func (s *Service) copyBinary(exe string) error {
	src, err := os.Open(exe)
	if err != nil {
		return fmt.Errorf("copy %s: %w", exe, err)
	}

	defer func() { _ = src.Close() }()

	info, err := src.Stat()
	if err != nil {
		return fmt.Errorf("copy %s: %w", exe, err)
	}

	temp := filepath.Join(s.home.BinDir(), ".tmp-"+filepath.Base(s.home.LauncherPath())+"-"+rand.Text())

	if err := platform.CreateStoredFile(temp, info.Mode().Perm(), src); err != nil {
		return fmt.Errorf("copy %s to %s: %w", exe, temp, errors.Join(err, os.Remove(temp)))
	}

	return s.swapLauncher(temp)
}

// swapLauncher renames the temporary copy at temp over composer.exe, giving
// a refusal of Windows the busy wait of the phpv folder. A running program
// makes Windows fail the rename with a sharing violation, which no fs error
// matches, so every refusal counts as a launcher in use: composer.exe stays
// as it was all the same. A temporary file that no longer exists is no
// refusal of Windows: another phpv that cleaned bin removed it, so the
// error says that and never names a launcher in use.
func (s *Service) swapLauncher(temp string) error {
	err := s.home.Rename(temp, s.home.LauncherPath())
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("put %s in place of %s: %w", temp, s.home.LauncherPath(), err)
	}

	if err != nil {
		return &launcherInUseError{path: s.home.LauncherPath(), err: errors.Join(err, os.Remove(temp))}
	}

	return nil
}
