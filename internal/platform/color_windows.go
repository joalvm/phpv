package platform

import (
	"os"

	"golang.org/x/sys/windows"
)

// EnableColor reports whether f shows color, and makes it show color when
// it can. It is true for a console handle whose mode takes virtual
// terminal sequences, which it turns on when they are off. A file, a pipe,
// the NUL device, a closed file and nil show no color, and neither does a
// console that refuses the mode, like one of an old Windows.
func EnableColor(f *os.File) bool {
	handle := windows.Handle(f.Fd())

	var mode uint32
	if windows.GetConsoleMode(handle, &mode) != nil {
		return false
	}

	if mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING != 0 {
		return true
	}

	return windows.SetConsoleMode(handle, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}
