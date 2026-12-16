package platform

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// busyRetryInterval is how long a rename or a removal that Windows refuses
// as busy waits between two tries.
const busyRetryInterval = 20 * time.Millisecond

// RenameWithin renames oldpath to newpath, and tries again a rename that
// Windows refuses as busy until wait has passed since the first try, then
// returns the error of the last try. Only Windows refuses a rename while
// another program holds a file, so only there does it try again.
func RenameWithin(oldpath, newpath string, wait time.Duration) error {
	return retryBusy(wait, func() error { return os.Rename(oldpath, newpath) })
}

// RemoveAllWithin removes path and what it holds, as os.RemoveAll does, and
// tries again, as RenameWithin does, while Windows refuses it as busy.
func RemoveAllWithin(path string, wait time.Duration) error {
	return retryBusy(wait, func() error { return os.RemoveAll(path) })
}

// retryBusy calls do until it does not fail as busy or wait has passed since
// the first call, and returns the error of the last one.
func retryBusy(wait time.Duration, do func() error) error {
	deadline := time.Now().Add(wait)

	for {
		err := do()
		if err == nil || !IsBusy(err) || time.Now().After(deadline) {
			return err
		}

		time.Sleep(busyRetryInterval)
	}
}

// IsBusy reports whether err is how Windows refuses to rename or delete a
// file while another handle holds it without delete sharing: access denied
// or a sharing violation.
func IsBusy(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}
