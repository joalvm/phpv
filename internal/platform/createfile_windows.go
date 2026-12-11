package platform

// holdForks does nothing on Windows: a program that starts there inherits
// no handle that this program did not hand to it, so it never holds a
// file that this program has open, and Windows has no "text file busy".
func holdForks() (release func()) {
	return func() {}
}
