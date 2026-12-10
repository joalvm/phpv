//go:build !windows

package platform

import "os"

// Rename renames oldpath to newpath as os.Rename does. Only Windows
// refuses a rename while another program holds a file, so only there does
// Rename try again.
func Rename(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}
