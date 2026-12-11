package platform

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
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
		t.Skipf("no console is attached to the test, so the real one cannot be tried: %v", err)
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

// fakeConsole answers for a console handle: whether the handle is one, the
// bits of its mode, and whether it refuses the mode that asks for virtual
// terminal processing.
type fakeConsole struct {
	notAConsole bool
	mode        uint32
	refuses     bool
	// sets is the modes that EnableColor asked to set.
	sets []uint32
}

func (f *fakeConsole) get(_ windows.Handle, mode *uint32) error {
	if f.notAConsole {
		return windows.ERROR_INVALID_HANDLE
	}

	*mode = f.mode

	return nil
}

func (f *fakeConsole) set(_ windows.Handle, mode uint32) error {
	f.sets = append(f.sets, mode)

	if f.refuses {
		return windows.ERROR_INVALID_PARAMETER
	}

	f.mode = mode

	return nil
}

func TestEnableColor_WithoutAnAttachedConsole(t *testing.T) {
	t.Parallel()

	const (
		vt      = windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
		output  = windows.ENABLE_PROCESSED_OUTPUT
		wrapped = windows.ENABLE_WRAP_AT_EOL_OUTPUT
	)

	tests := []struct {
		name     string
		console  fakeConsole
		want     bool
		wantSets []uint32
	}{
		{name: "a_console_that_takes_virtual_terminal_processing", console: fakeConsole{mode: output | wrapped}, want: true, wantSets: []uint32{output | wrapped | vt}},
		{name: "a_console_with_it_already_on", console: fakeConsole{mode: output | vt}, want: true},
		{name: "a_console_that_refuses_it", console: fakeConsole{mode: output | wrapped, refuses: true}, want: false, wantSets: []uint32{output | wrapped | vt}},
		{name: "a_stream_that_is_not_a_console", console: fakeConsole{notAConsole: true}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			console := tc.console

			if got := enableColor(&console, 0); got != tc.want {
				t.Errorf("enableColor() = %v, want %v", got, tc.want)
			}

			if diff := cmp.Diff(tc.wantSets, console.sets, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("modes enableColor set (-want +got):\n%s", diff)
			}
		})
	}
}
