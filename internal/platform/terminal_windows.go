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

// TerminalWidth returns how many columns the window of the console f shows, or
// 0 when f is no console that shows text.
func TerminalWidth(f *os.File) int {
	var info windows.ConsoleScreenBufferInfo

	if err := windows.GetConsoleScreenBufferInfo(windows.Handle(f.Fd()), &info); err != nil {
		return 0
	}

	return int(info.Window.Right-info.Window.Left) + 1
}
