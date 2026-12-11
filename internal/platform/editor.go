package platform

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// ErrNoEditor is the lack of a text editor to open: no EDITOR names one,
// and the system has no default editor that phpv knows.
var ErrNoEditor = errors.New("no EDITOR is set, and this system has no default text editor")

// EditorError is a text editor that did not start, or that ended with an
// error.
type EditorError struct {
	// Program is the program of the text editor, as EDITOR names it.
	Program string
	// Err is why: the start that failed, or the exit status.
	Err error
}

// Error names the program and why it failed.
func (e *EditorError) Error() string {
	return fmt.Sprintf("the text editor %s failed: %v", e.Program, e.Err)
}

// Unwrap returns why the program failed.
func (e *EditorError) Unwrap() error {
	return e.Err
}

// Editor is the text editor of the user: the program of the EDITOR
// environment variable, or, when it is empty, the default editor of the
// system, which on Windows is Notepad.
type Editor struct {
	// Command is the value of EDITOR: a program and its arguments. Empty
	// means the default editor.
	Command string

	// Stdin, Stdout and Stderr are the streams of the program of Command,
	// so a text editor that runs in the terminal can use it. Nil streams
	// are the null device. The default editor gets none. Stdin reaches the
	// program only when it is a file, like the terminal: a program can read
	// any other reader only through a copy that runs ahead of it, which
	// would take the answers that phpv reads for itself next.
	Stdin          io.Reader
	Stdout, Stderr io.Writer
}

// Waits reports whether Open returns only when the user is done with the
// file: it does for the program of EDITOR, as for Git, and it does not for
// the default editor, because a window program can return before its
// window closes.
func (e Editor) Waits() bool {
	return strings.TrimSpace(e.Command) != ""
}

// Open opens the file at path in the text editor. For the program of
// EDITOR, which gets the file as its last argument, it returns when the
// program exits; a program that does not start, or that exits with a code
// other than 0, is an *EditorError. Without EDITOR, it starts the default
// editor and returns at once, or returns ErrNoEditor on a system that has
// none.
func (e Editor) Open(ctx context.Context, path string) error {
	if !e.Waits() {
		program, err := defaultEditorProgram()
		if err != nil {
			return err
		}

		return startWithoutWaiting(ctx, program, path)
	}

	words, err := splitCommandLine(e.Command)
	if err != nil {
		return &EditorError{Program: e.Command, Err: err}
	}

	if len(words) == 0 || words[0] == "" {
		return &EditorError{Program: e.Command, Err: errors.New("it names no program")}
	}

	cmd := exec.CommandContext(ctx, words[0], append(words[1:], path)...)
	cmd.Stdout, cmd.Stderr = e.Stdout, e.Stderr

	if stdin, isFile := e.Stdin.(*os.File); isFile {
		cmd.Stdin = stdin
	}

	if err := cmd.Run(); err != nil {
		return &EditorError{Program: words[0], Err: err}
	}

	return nil
}

// startWithoutWaiting starts program with args and lets it go: a program
// with a window of its own, which phpv cannot tell when the user is done
// with.
func startWithoutWaiting(ctx context.Context, program string, args ...string) error {
	cmd := exec.CommandContext(ctx, program, args...)

	if err := cmd.Start(); err != nil {
		return &EditorError{Program: program, Err: err}
	}

	if err := cmd.Process.Release(); err != nil {
		return &EditorError{Program: program, Err: err}
	}

	return nil
}
