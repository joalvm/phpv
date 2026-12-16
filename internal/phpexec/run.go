package phpexec

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/joalvm/phpv/internal/platform"
)

// outputWait is how long a run waits for the end of the output of a PHP
// that has ended. A program that PHP started inherits that output, and can
// hold it open long after.
const outputWait = time.Second

// output is what one run of PHP printed, and the code it exited with.
type output struct {
	stdout string
	stderr string
	code   int
}

// start runs PHP with the php.ini at ini, or with none (-n) when ini is
// "", and args. PHP gets phpv's environment without the variables that
// would make it read another php.ini. The error is for a PHP that did not
// run to its end: one that cannot start, or that ctx stopped. A PHP that
// ran returns its output, whatever its exit code. A PHP that outlives its
// wait is stopped, and the error is a *TimeoutError.
func (p PHP) start(ctx context.Context, ini string, args ...string) (output, error) {
	flags := []string{"-n"}
	if ini != "" {
		flags = []string{"-c", ini}
	}

	return p.capture(ctx, withoutIniVariables(p.environ()), append(flags, args...)...)
}

// shell runs PHP with args alone, as a shell runs it: no -n and no -c, and
// phpv's environment unchanged, PHPRC and PHP_INI_SCAN_DIR included, so PHP
// reads its php.ini as it does for a user. Its error is that of start.
func (p PHP) shell(ctx context.Context, args ...string) (output, error) {
	return p.capture(ctx, p.environ(), args...)
}

// capture runs PHP with args in the environment environ, and returns what
// it printed. Its error is that of start.
//
// PHP starts in the folder of its php.exe. When php.ini names an extension
// by a relative path, Windows looks for the DLL in the folder of php.exe,
// then in the system folders, then in the current folder: started in a
// project, PHP would load a DLL that the project planted there. The path
// of php.exe is absolute, as the phpv folder is.
//
// The run ends after the wait of p, which stops PHP, and at most outputWait
// later when a program that PHP started still holds its output.
func (p PHP) capture(ctx context.Context, environ []string, args ...string) (output, error) {
	wait := p.bound()

	runCtx, cancel := context.WithTimeoutCause(ctx, wait, &TimeoutError{Exe: p.exe, Wait: wait})
	defer cancel()

	cmd := exec.CommandContext(runCtx, p.exe, args...)
	cmd.Env = environ
	cmd.Dir = filepath.Dir(p.exe)
	cmd.WaitDelay = outputWait

	var stdout, stderr strings.Builder

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	err := cmd.Run()

	// A PHP that the context killed exits with an error code of its own.
	if runCtx.Err() != nil {
		return output{}, p.stopped(runCtx)
	}

	exit, exited := errors.AsType[*exec.ExitError](err)
	if err != nil && !exited {
		return output{}, fmt.Errorf("run %s: %w", p.exe, err)
	}

	out := output{stdout: stdout.String(), stderr: stderr.String()}
	if exited {
		out.code = exit.ExitCode()
	}

	return out, nil
}

// stopped returns the error of a run that runCtx ended. Its cause says which
// came first: the wait, a *TimeoutError, or the end of the context of the
// caller, so a caller that gives up never gets a *TimeoutError.
func (p PHP) stopped(runCtx context.Context) error {
	if timeout, ok := errors.AsType[*TimeoutError](context.Cause(runCtx)); ok {
		return timeout
	}

	return fmt.Errorf("run %s: %w", p.exe, runCtx.Err())
}

// withoutIniVariables returns environ without PHPRC, which names the
// folder of another php.ini, and PHP_INI_SCAN_DIR, which adds the ini
// files of other folders. Windows names them in any case.
func withoutIniVariables(environ []string) []string {
	return slices.DeleteFunc(slices.Clone(environ), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")

		return strings.EqualFold(name, "PHPRC") || strings.EqualFold(name, "PHP_INI_SCAN_DIR")
	})
}

// nonBlankLines returns the lines that PHP printed in text and that hold
// more than spaces, as UTF-8, without their surrounding spaces and line ends.
func nonBlankLines(text string) []string {
	var lines []string

	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, decodeLine(line))
		}
	}

	return lines
}

// decodeLine returns a line that PHP printed as UTF-8. PHP prints the path of
// a file in the ANSI code page of Windows, and the value of a variable and the
// messages of Windows in UTF-8. One line can hold both: a library that does
// not load comes as (tried: <path> (<message>), <path> (<message>)). So each
// part that a parenthesis ends is decoded on its own. No code page of Windows
// writes the byte of a parenthesis inside another letter.
func decodeLine(line string) string {
	var decoded strings.Builder

	for line != "" {
		end := strings.IndexAny(line, "()") + 1
		if end == 0 {
			end = len(line)
		}

		decoded.WriteString(platform.FromANSI(line[:end]))
		line = line[end:]
	}

	return decoded.String()
}
