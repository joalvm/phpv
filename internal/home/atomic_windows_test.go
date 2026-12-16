package home

import (
	"path/filepath"
	"sync"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestWriteFile_KeepsATargetHeldOpenWithoutDeleteSharing(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "php.ini")
	writeTestFile(t, path, "memory_limit = 128M\n")

	// A program that reads php.ini, like PHP at startup, opens it without
	// delete sharing, and Windows refuses to replace a file open that way.
	// A write that waits the 2 seconds of production finds the file free
	// after the trap's delay and succeeds, which is the failure.
	release := holdOpen(t, path)
	disarm := platformtest.TrapLongWait(release)

	err := New(t.TempDir(), Options{BusyWait: testBusyWait}).WriteFile(path, []byte("memory_limit = -1\n"))

	disarm()

	if !platform.IsBusy(err) {
		t.Fatalf("WriteFile(%q) while another handle holds it error = %v, want a busy error", path, err)
	}

	assertNamesPath(t, err, path)
	assertContent(t, path, "memory_limit = 128M\n")
	assertEntries(t, dir, "php.ini")
}

// holdOpen opens path for reading, sharing reads and writes but not
// deletes, until the test ends or the function it returns is called.
func holdOpen(t *testing.T, path string) (release func()) {
	t.Helper()

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}

	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}

	release = sync.OnceFunc(func() { _ = windows.CloseHandle(handle) })
	t.Cleanup(release)

	return release
}
