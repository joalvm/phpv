package platform

import (
	"os"
	"testing"
)

func TestIsTerminal_TheConsoleIsATerminal(t *testing.T) {
	t.Parallel()

	// CONIN$ opens the input of the console that the test process is
	// attached to, whatever its own stdin is.
	console, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open the console input: %v", err)
	}

	t.Cleanup(func() { _ = console.Close() })

	if !IsTerminal(console) {
		t.Errorf("IsTerminal(CONIN$) = false, want true")
	}
}

func TestIsTerminal_NulIsNoTerminal(t *testing.T) {
	t.Parallel()

	// NUL is a character device too, as a console is, but nobody types
	// into it.
	nul, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}

	t.Cleanup(func() { _ = nul.Close() })

	if IsTerminal(nul) {
		t.Errorf("IsTerminal(%s) = true, want false", os.DevNull)
	}
}

func TestTerminalWidth_IsTheOneOfTheWindowOfTheConsole(t *testing.T) {
	t.Parallel()

	// CONOUT$ opens the screen of the console that the test process is
	// attached to, whatever its own stdout is.
	console, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open the screen of the console: %v", err)
	}

	t.Cleanup(func() { _ = console.Close() })

	if got := TerminalWidth(console); got < 1 {
		t.Errorf("TerminalWidth(CONOUT$) = %d, want the columns of its window", got)
	}

	nul, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}

	t.Cleanup(func() { _ = nul.Close() })

	if got := TerminalWidth(nul); got != 0 {
		t.Errorf("TerminalWidth(%s) = %d, want 0", os.DevNull, got)
	}
}
