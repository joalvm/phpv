package composer

import (
	"context"
	"os"
	"os/signal"
	"path/filepath"
	"slices"

	"github.com/joalvm/phpv/internal/phpexec"
)

// activePHP returns the path of the PHP of the active version, which may
// not be there: the link of the active version points at no version, or
// at a version without its PHP.
func (s *Service) activePHP() string {
	return filepath.Join(s.home.CurrentPath(), phpName)
}

// launchEnviron returns the environment of phpv with COMPOSER_HOME as its
// last entry. os/exec keeps the last value of a name that an environment
// holds twice, compared without case on Windows, so it overrides the one
// of the user and leaves every other entry as it is, in its order.
func (s *Service) launchEnviron() []string {
	return append(os.Environ(), "COMPOSER_HOME="+s.home.ComposerDir())
}

// launchFiles returns the PHP of the active version and composer.phar, the
// two files of a run of Composer. Without the first it returns what
// missingPHP does, and without the second, ErrNotInstalled.
func (s *Service) launchFiles() (exe, phar string, err error) {
	exe = s.activePHP()

	there, err := exists(exe)
	if err != nil {
		return "", "", err
	}

	if !there {
		return "", "", s.missingPHP()
	}

	phar = s.home.ComposerPharPath()

	there, err = exists(phar)
	if err != nil {
		return "", "", err
	}

	if !there {
		return "", "", ErrNotInstalled
	}

	return exe, phar, nil
}

// Launch runs composer.phar with the PHP of the active version and args,
// as a user typed them, and returns the exit code of PHP. PHP gets the
// streams of the launcher, which is the console when they are files, and
// the environment of phpv, so it reads its php.ini as a PHP run from a
// shell does, but for COMPOSER_HOME: it is the folder of Composer, whatever
// the user set, so composer global keeps its packages in the phpv folder.
// Launch reads nothing from the phpv folder but the two files it runs, unless
// one is missing, and never takes its lock: a launcher waits for no other
// phpv.
//
// When current points at a damaged version it returns a *home.DamagedError.
// Without the PHP of the active version it returns ErrNoActiveVersion, and
// without composer.phar, ErrNotInstalled. A PHP that cannot start is a
// *phpFailedError.
//
// While PHP runs, Launch holds os.Interrupt: Ctrl+C reaches PHP, which
// lets Composer stop cleanly, and not the launcher, which stays alive to
// return the exit code of Composer. On Windows, a program that has called
// signal.Notify for os.Interrupt does not exit on Ctrl+C.
func (s *Service) Launch(ctx context.Context, args []string, streams phpexec.Streams) (int, error) {
	exe, phar, err := s.launchFiles()
	if err != nil {
		return 0, err
	}

	interrupts := make(chan os.Signal, 1)

	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)

	code, err := phpexec.NewWithEnviron(exe, s.launchEnviron).Attach(ctx, slices.Concat([]string{phar}, args), streams)
	if err != nil {
		return 0, &phpFailedError{exe: exe, err: err}
	}

	return code, nil
}

// missingPHP returns why current leads to no php.exe: the version that it
// points at is damaged, or no version is active.
func (s *Service) missingPHP() error {
	minor, err := s.home.Active()
	if err == nil && minor != "" {
		if err := s.home.CheckDamaged(minor); err != nil {
			return err
		}
	}

	return ErrNoActiveVersion
}
