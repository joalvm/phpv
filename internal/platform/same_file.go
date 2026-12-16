package platform

import "os"

// SameFile reports whether a and b are one file or one folder on disk,
// whatever way each is spelled: in another case, with its short 8.3 name, or
// through a junction. A path that does not exist, or that the system cannot
// read, is no file that another one can be.
func SameFile(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)

	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}
