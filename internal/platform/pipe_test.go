package platform

import (
	"errors"
	"io"
	"os"
	"testing"
)

func TestUntilUnread_DropsWhatComesAfterTheReaderLeft(t *testing.T) {
	t.Parallel()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = writer.Close() })

	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}

	if n, err := UntilUnread(writer).Write([]byte("a line")); n != 6 || err != nil {
		t.Errorf("Write to a pipe that nobody reads = %d, %v, want 6 and no error", n, err)
	}
}

func TestUntilUnread_ReturnsAnyOtherFailure(t *testing.T) {
	t.Parallel()

	if _, err := UntilUnread(fullDisk{}).Write([]byte("a line")); !errors.Is(err, io.ErrShortWrite) {
		t.Errorf("Write to a full disk error = %v, want the one of the disk", err)
	}
}

// fullDisk takes nothing of what is written to it.
type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, io.ErrShortWrite }
