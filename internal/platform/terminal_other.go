//go:build !windows

package platform

import "os"

// IsTerminal reports whether f is a character device, as a terminal is.
// A file, a pipe, a closed file and nil are no terminal. Until other
// systems are supported, the mode is enough: it also counts /dev/null,
// which only means a question that reads the end of its input.
func IsTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}

	return info.Mode()&os.ModeCharDevice != 0
}

// TerminalWidth returns 0, which is no terminal to ask: the columns of one are
// read when other systems are supported.
func TerminalWidth(*os.File) int { return 0 }
