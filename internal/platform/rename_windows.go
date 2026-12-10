package platform

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// busyWait is how long Rename tries again a rename that Windows refuses
// because another program holds a file, as Go's own tools do on Windows.
const busyWait = 2 * time.Second

// renameRetryInterval is how long Rename waits between two tries.
const renameRetryInterval = 20 * time.Millisecond

// Rename renames oldpath to newpath as os.Rename does. When Windows refuses
// it with access denied or a sharing violation, as while an antivirus scans
// a new php.exe, Rename tries again for up to 2 seconds, then returns the
// error of the last try (Errors, Busy files).
func Rename(oldpath, newpath string) error {
	return renameWithin(oldpath, newpath, busyWait)
}

// renameWithin renames oldpath to newpath, and tries again a rename that
// Windows refuses as busy until wait has passed since the first try.
func renameWithin(oldpath, newpath string, wait time.Duration) error {
	deadline := time.Now().Add(wait)

	for {
		err := os.Rename(oldpath, newpath)
		if err == nil || !busy(err) || time.Now().After(deadline) {
			return err
		}

		time.Sleep(renameRetryInterval)
	}
}

// busy reports whether err is how Windows refuses a rename while another
// handle holds a file without delete sharing.
func busy(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}
