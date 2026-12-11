package platform

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestEnableColor_FilesPipesAndNulShowNoColor(t *testing.T) {
	t.Parallel()

	file, err := os.Create(filepath.Join(t.TempDir(), "out.txt"))
	if err != nil {
		t.Fatalf("create a file: %v", err)
	}

	t.Cleanup(func() { _ = file.Close() })

	closed, err := os.Create(filepath.Join(t.TempDir(), "closed.txt"))
	if err != nil {
		t.Fatalf("create a file: %v", err)
	}

	if err := closed.Close(); err != nil {
		t.Fatalf("close %s: %v", closed.Name(), err)
	}

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}

	t.Cleanup(func() { _, _ = reader.Close(), writer.Close() })

	// NUL is a character device too, as a console is, but it shows no
	// color.
	nul, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}

	t.Cleanup(func() { _ = nul.Close() })

	tests := []struct {
		name string
		file *os.File
	}{
		{name: "regular_file", file: file},
		{name: "closed_file", file: closed},
		{name: "pipe_reader", file: reader},
		{name: "pipe_writer", file: writer},
		{name: "nul", file: nul},
		{name: "nil", file: nil},
	}

	for _, tc := range tests {
		if EnableColor(tc.file) {
			t.Errorf("EnableColor(%s) = true, want false", tc.name)
		}
	}
}

func TestEnableColor_TurnsOnVirtualTerminalProcessingOfAConsole(t *testing.T) {
	// The mode of the console belongs to the whole process, and the test
	// restores it before it ends, so it runs alone.

	// CONOUT$ opens the output of the console that the test process is
	// attached to, whatever its own stdout is.
	console, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open the console output: %v", err)
	}

	t.Cleanup(func() { _ = console.Close() })

	handle := windows.Handle(console.Fd())

	var original uint32
	if err := windows.GetConsoleMode(handle, &original); err != nil {
		t.Fatalf("read the mode of the console: %v", err)
	}

	t.Cleanup(func() { _ = windows.SetConsoleMode(handle, original) })

	for _, start := range []uint32{original &^ windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING, original | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING} {
		if err := windows.SetConsoleMode(handle, start); err != nil {
			t.Fatalf("set the mode of the console to %#x: %v", start, err)
		}

		if !EnableColor(console) {
			t.Errorf("EnableColor(CONOUT$) with the mode %#x = false, want true", start)
		}

		var mode uint32
		if err := windows.GetConsoleMode(handle, &mode); err != nil || mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING == 0 {
			t.Errorf("mode of the console after EnableColor = %#x, %v, want virtual terminal processing on", mode, err)
		}
	}
}
