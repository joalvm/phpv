package platform

import (
	"os"

	"golang.org/x/sys/windows"
)

// IsTerminal reports whether f is a console, where someone can type an
// answer. GetConsoleMode succeeds only on a console handle, so a file, a
// pipe, the NUL device, a closed file and nil are no terminal.
func IsTerminal(f *os.File) bool {
	var mode uint32

	return windows.GetConsoleMode(windows.Handle(f.Fd()), &mode) == nil
}
