//go:build !windows

package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnableColor_APseudoTerminalShowsColorAndAFileDoesNot(t *testing.T) {
	t.Parallel()

	// Opening /dev/ptmx gives the master side of a new pseudo terminal,
	// the device a terminal emulator reads and writes.
	ptmx, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open a pseudo terminal: %v", err)
	}

	t.Cleanup(func() { _ = ptmx.Close() })

	file, err := os.Create(filepath.Join(t.TempDir(), "out.txt"))
	if err != nil {
		t.Fatalf("create a file: %v", err)
	}

	t.Cleanup(func() { _ = file.Close() })

	if !EnableColor(ptmx) {
		t.Errorf("EnableColor(/dev/ptmx) = false, want true")
	}

	if EnableColor(file) || EnableColor(nil) {
		t.Errorf("EnableColor(a file) or EnableColor(nil) = true, want false")
	}
}
