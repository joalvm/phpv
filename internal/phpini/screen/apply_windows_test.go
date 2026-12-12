package screen

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestApply_AFailedRenameClearsTheChangesAndCtrlSAgainFinishesIt(t *testing.T) {
	t.Parallel()

	h, m := applyFixture(t)

	// The first apply, with nothing pending, writes the php.ini of both.
	m = playAndSettle(t, m, "ctrl+s")
	ini := filepath.Join(versionFolder(t, h, "8.4"), "php.ini")

	// A program that reads php.ini, like PHP at startup, opens it without
	// delete sharing, and Windows refuses to replace a file open that way.
	release := holdOpen(t, ini)

	key, change := gdOnGlobally()
	m.pending[key] = change

	// An apply that waits the two seconds of production finds the php.ini
	// free after the trap's delay and replaces it, which is the failure. The
	// delay starts when PHP checks the php.ini of 8.5, the last of the
	// stages, which comes before the rename of the php.ini of 8.4.
	last := versionFolder(t, h, "8.5")
	phpexectest.WatchRuns(t, last)

	disarm := platformtest.TrapLongWaitOnRun(last, filepath.Join(last, phpexectest.RunLog), release)
	m = playAndSettle(t, m, "ctrl+s")

	disarm()

	frame := strings.Join(strings.Fields(m.View().Content), " ")
	if !strings.Contains(frame, "the php.ini of PHP 8.4 could not be replaced") || !strings.Contains(frame, "press ctrl+s again") {
		t.Errorf("the footer of a failed rename lacks the version or the hint of the screen:\n%s", frame)
	}

	if got := cellsOf(m.View().Content, "gd"); len(m.pending) != 0 || len(got) == 0 || got[0] != "on" {
		t.Errorf("after the failed rename %d changes are pending and gd reads %q, want none and on: the layers were written and read again", len(m.pending), got)
	}

	release()

	m = playAndSettle(t, m, "ctrl+s")
	if !strings.Contains(m.View().Content, "Applied. php.ini regenerated: 8.4") {
		t.Errorf("ctrl+s with nothing pending did not regenerate the php.ini of 8.4:\n%s", m.View().Content)
	}

	if text, err := os.ReadFile(ini); err != nil || !strings.Contains(string(text), "\nextension=php_gd.dll\n") {
		t.Errorf("the php.ini of 8.4 = %q, %v; want gd on", text, err)
	}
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
