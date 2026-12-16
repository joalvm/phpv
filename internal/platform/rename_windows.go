package platform

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// renameRetryInterval is how long RenameWithin waits between two tries.
const renameRetryInterval = 20 * time.Millisecond

// RenameWithin renames oldpath to newpath, and tries again a rename that
// Windows refuses as busy until wait has passed since the first try, then
// returns the error of the last try. Only Windows refuses a rename while
// another program holds a file, so only there does it try again.
func RenameWithin(oldpath, newpath string, wait time.Duration) error {
	deadline := time.Now().Add(wait)

	for {
		err := os.Rename(oldpath, newpath)
		if err == nil || !IsBusy(err) || time.Now().After(deadline) {
			return err
		}

		time.Sleep(renameRetryInterval)
	}
}

// IsBusy reports whether err is how Windows refuses to rename or delete a
// file while another handle holds it without delete sharing: access denied
// or a sharing violation.
func IsBusy(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}
