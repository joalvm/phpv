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

// Launch runs composer.phar with the PHP of the active version and args,
// as a user typed them, and returns the exit code of PHP. PHP gets the
// streams of the launcher, which is the console when they are files, and
// the environment of phpv, so it reads its php.ini as a PHP run from a
// shell does. Launch reads nothing from the phpv folder but the two files
// it runs, and never takes its lock: a launcher waits for no other phpv.
//
// Without the PHP of the active version it returns ErrNoActiveVersion, and
// without composer.phar, ErrNotInstalled. A PHP that cannot start is a
// *phpFailedError.
//
// While PHP runs, Launch holds os.Interrupt: Ctrl+C reaches PHP, which
// lets Composer stop cleanly, and not the launcher, which stays alive to
// return the exit code of Composer. On Windows, a program that has called
// signal.Notify for os.Interrupt does not exit on Ctrl+C.
func (s *Service) Launch(ctx context.Context, args []string, streams phpexec.Streams) (int, error) {
	exe := s.activePHP()

	there, err := exists(exe)
	if err != nil {
		return 0, err
	}

	if !there {
		return 0, ErrNoActiveVersion
	}

	phar := s.home.ComposerPharPath()

	there, err = exists(phar)
	if err != nil {
		return 0, err
	}

	if !there {
		return 0, ErrNotInstalled
	}

	interrupts := make(chan os.Signal, 1)

	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)

	code, err := phpexec.New(exe).Attach(ctx, slices.Concat([]string{phar}, args), streams)
	if err != nil {
		return 0, &phpFailedError{exe: exe, err: err}
	}

	return code, nil
}
