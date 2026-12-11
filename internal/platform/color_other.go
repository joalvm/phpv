//go:build !windows

package platform

import "os"

// EnableColor reports whether f shows color: a terminal does, and a file,
// a pipe, a closed file and nil do not. Other systems need no mode turned
// on, so it only asks IsTerminal.
func EnableColor(f *os.File) bool {
	return IsTerminal(f)
}
