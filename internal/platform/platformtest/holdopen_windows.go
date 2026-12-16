package platformtest

import (
	"sync"
	"testing"

	"golang.org/x/sys/windows"
)

// HoldOpen opens path for reading, sharing reads and writes but not
// deletes, as a program that runs a file or an antivirus that scans it
// does, until the test ends or the function it returns is called. Windows
// refuses to rename or delete a file that is open this way, and lets others
// read and write it.
func HoldOpen(tb testing.TB, path string) (release func()) {
	tb.Helper()

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		tb.Fatalf("encode %s: %v", path, err)
	}

	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		tb.Fatalf("open %s: %v", path, err)
	}

	// Closing a handle twice could close one that another call got in the
	// meantime, so only the first call closes it.
	release = sync.OnceFunc(func() { _ = windows.CloseHandle(handle) })
	tb.Cleanup(release)

	return release
}
