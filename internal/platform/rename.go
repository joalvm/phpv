package platform

import "time"

// BusyWait is how long Rename tries again a rename that Windows refuses
// because another program holds a file, as Go's own tools do on Windows.
// A test that holds a file passes RenameWithin a shorter wait.
const BusyWait = 2 * time.Second

// Rename renames oldpath to newpath as os.Rename does. When Windows refuses
// it with access denied or a sharing violation, as while an antivirus scans
// a new php.exe, Rename tries again for up to BusyWait, then returns the
// error of the last try (Errors, Busy files). Only Windows refuses a rename
// while another program holds a file, so only there does it try again.
func Rename(oldpath, newpath string) error {
	return RenameWithin(oldpath, newpath, BusyWait)
}
