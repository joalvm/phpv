package platformtest

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// ShortPath returns the 8.3 spelling of the existing path, the one that an
// old program or a PATH entry may use for the same folder or file. It skips
// the test when the volume of path keeps no short names, and stops it when
// Windows cannot read the path.
func ShortPath(tb testing.TB, path string) string {
	tb.Helper()

	long, err := windows.UTF16PtrFromString(path)
	if err != nil {
		tb.Fatal(err)
	}

	size, err := windows.GetShortPathName(long, nil, 0)
	if err != nil {
		tb.Fatalf("GetShortPathName of %s: %v", path, err)
	}

	buffer := make([]uint16, size)
	if _, err := windows.GetShortPathName(long, &buffer[0], size); err != nil {
		tb.Fatalf("GetShortPathName of %s: %v", path, err)
	}

	short := windows.UTF16ToString(buffer)
	if strings.EqualFold(short, path) {
		tb.Skipf("the volume of %s keeps no 8.3 short names", path)
	}

	return short
}
