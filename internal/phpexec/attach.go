package phpexec

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
)

// Streams are the three streams of a PHP that runs attached to the
// console of phpv. A stream that is nil is empty on stdin, and discarded
// on stdout and stderr.
type Streams struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Attach runs PHP with args alone: no -n and no -c, and phpv's environment
// unchanged, PHPRC and PHP_INI_SCAN_DIR included, so PHP reads its php.ini
// as it does when a user runs it from a shell. A stream of streams that is
// an *os.File reaches PHP as that file, so PHP sees the terminal; any other
// stream is copied. It returns the exit code of PHP, whatever it is. The
// error is for a PHP that cannot start, or that ctx stopped. It has no wait:
// Composer runs for as long as its command takes. A program that PHP started
// and that still holds a copied stream is waited for no longer than
// outputWait after PHP ends or ctx stops it.
func (p PHP) Attach(ctx context.Context, args []string, streams Streams) (int, error) {
	cmd := exec.CommandContext(ctx, p.exe, args...)
	cmd.Env = p.environ()
	cmd.Dir = p.dir
	cmd.WaitDelay = outputWait
	cmd.Stdin, cmd.Stdout, cmd.Stderr = streams.Stdin, streams.Stdout, streams.Stderr

	err := cmd.Run()

	// A PHP that ctx killed exits with an error code of its own.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return 0, fmt.Errorf("run %s: %w", p.exe, ctxErr)
	}

	if exit, exited := errors.AsType[*exec.ExitError](err); exited {
		return exit.ExitCode(), nil
	}

	// ErrWaitDelay is for a PHP that ended well and left such a program.
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return 0, fmt.Errorf("run %s: %w", p.exe, err)
	}

	return 0, nil
}
