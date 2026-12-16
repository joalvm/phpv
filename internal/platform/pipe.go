package platform

import (
	"fmt"
	"io"
)

// untilUnread writes to a pipe until nobody reads it.
type untilUnread struct {
	out io.Writer
}

// UntilUnread returns a writer to out that takes, and drops, what comes after
// the program at the other end of a pipe stopped reading, as head does once it
// has its lines. That is no failure of what phpv was asked for, so a command
// goes on to its end and exits as if all of it was read.
func UntilUnread(out io.Writer) io.Writer {
	return untilUnread{out: out}
}

// Write writes data, or drops it when nobody reads the pipe.
func (w untilUnread) Write(data []byte) (int, error) {
	n, err := w.out.Write(data)
	if err == nil || isUnread(err) {
		return len(data), nil
	}

	return n, fmt.Errorf("write the output: %w", err)
}
