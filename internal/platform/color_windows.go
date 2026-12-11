package platform

import (
	"os"

	"golang.org/x/sys/windows"
)

// consoleModes is the two calls of Windows that read and set the mode of a
// console handle, so a test can answer for a console that takes virtual
// terminal processing, one that refuses it, and a handle that is no
// console, none of which needs a console attached to the test.
type consoleModes interface {
	// get reads the mode of the console handle into mode, and fails for a
	// handle that is no console.
	get(handle windows.Handle, mode *uint32) error
	// set gives the console handle a mode, and fails for a console that
	// refuses one of its bits.
	set(handle windows.Handle, mode uint32) error
}

// systemConsole is the console that Windows gives the process.
type systemConsole struct{}

func (systemConsole) get(handle windows.Handle, mode *uint32) error {
	return windows.GetConsoleMode(handle, mode)
}

func (systemConsole) set(handle windows.Handle, mode uint32) error {
	return windows.SetConsoleMode(handle, mode)
}

// EnableColor reports whether f shows color, and makes it show color when
// it can. It is true for a console handle whose mode takes virtual
// terminal sequences, which it turns on when they are off. A file, a pipe,
// the NUL device, a closed file and nil show no color, and neither does a
// console that refuses the mode, like one of an old Windows.
func EnableColor(f *os.File) bool {
	return enableColor(systemConsole{}, windows.Handle(f.Fd()))
}

// enableColor is EnableColor for the console handle that modes reads and
// sets.
func enableColor(modes consoleModes, handle windows.Handle) bool {
	var mode uint32
	if modes.get(handle, &mode) != nil {
		return false
	}

	if mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING != 0 {
		return true
	}

	return modes.set(handle, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}
