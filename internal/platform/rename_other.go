//go:build !windows

package platform

import (
	"os"
	"time"
)

// RenameWithin renames oldpath to newpath as os.Rename does. Only Windows
// refuses a rename while another program holds a file, so only there does
// RenameWithin try again, and wait has no use here.
func RenameWithin(oldpath, newpath string, _ time.Duration) error {
	return os.Rename(oldpath, newpath)
}

// IsBusy reports whether err is how Windows refuses to rename or delete a
// file while another handle holds it. No other system refuses that, so it
// is always false.
func IsBusy(error) bool {
	return false
}
