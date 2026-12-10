package phpexec

import (
	"fmt"
	"strings"
)

// StartupError is a php.ini that PHP does not start cleanly with. Lines
// holds the lines of PHP's output that name the problems or, when PHP did
// not run, every line of its output, stdout first. ExitCode is the code
// PHP exited with.
type StartupError struct {
	Exe      string
	Ini      string
	Lines    []string
	ExitCode int
}

// Error names PHP, the php.ini, and the lines of the problems.
func (e *StartupError) Error() string {
	ini := e.Ini
	if ini == "" {
		ini = "no php.ini"
	}

	if len(e.Lines) == 0 {
		return fmt.Sprintf("start %s with %s: PHP printed nothing and exited with code %d", e.Exe, ini, e.ExitCode)
	}

	return fmt.Sprintf("start %s with %s: %s", e.Exe, ini, strings.Join(e.Lines, "; "))
}
