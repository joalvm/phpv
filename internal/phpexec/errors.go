package phpexec

import (
	"fmt"
	"strings"
	"time"
)

// StartupError is a php.ini that PHP does not start cleanly with, or a PHP
// that does not start at all. Lines holds the lines of PHP's output that name
// the problems or, when PHP did not run, every line of its output, stdout
// first. ExitCode is the code PHP exited with.
type StartupError struct {
	Exe string
	Ini string

	// Shell reports that PHP started as a shell starts it, with the php.ini
	// that it finds, so Ini is empty.
	Shell bool

	Lines    []string
	ExitCode int
}

// Error names PHP, the php.ini, and the lines of the problems.
func (e *StartupError) Error() string {
	ini := e.Ini

	switch {
	case e.Shell:
		ini = "the php.ini that it finds"
	case ini == "":
		ini = "no php.ini"
	}

	if len(e.Lines) == 0 {
		return fmt.Sprintf("start %s with %s: PHP printed nothing and exited with code %d", e.Exe, ini, e.ExitCode)
	}

	return fmt.Sprintf("start %s with %s: %s", e.Exe, ini, strings.Join(e.Lines, "; "))
}

// TimeoutError is a PHP that phpv stopped because it ran past its wait.
type TimeoutError struct {
	// Exe is the path of the php.exe that did not end.
	Exe string
	// Wait is how long phpv let it run.
	Wait time.Duration
}

// Error names the php.exe and the wait.
func (e *TimeoutError) Error() string {
	return fmt.Sprintf("run %s: it did not end within %s", e.Exe, e.Wait)
}
