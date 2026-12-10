//go:build !windows

package platform

import (
	"os"
	"testing"
)

func TestIsTerminal_APseudoTerminalIsATerminal(t *testing.T) {
	t.Parallel()

	// Opening /dev/ptmx gives the master side of a new pseudo terminal,
	// the device a terminal emulator reads and writes.
	ptmx, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open a pseudo terminal: %v", err)
	}

	t.Cleanup(func() { _ = ptmx.Close() })

	if !IsTerminal(ptmx) {
		t.Errorf("IsTerminal(/dev/ptmx) = false, want true")
	}
}
