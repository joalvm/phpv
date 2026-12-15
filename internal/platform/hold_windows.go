package platform

import (
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/windows"
)

// HoldFile opens the file at path for reading, shared for reading only, and
// returns what releases it. While it is held, Windows refuses every program
// that tries to write the file, delete it, rename it or rename its folder,
// and still lets programs read it and start it. os.Open is not enough: it
// shares writing, so another program could replace the content of a file
// that it holds. A file that another handle has open for writing cannot be
// held, and a file that does not exist gives an error that matches
// fs.ErrNotExist.
func HoldFile(path string) (io.Closer, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, fmt.Errorf("hold %s: %w", path, err)
	}

	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, fmt.Errorf("hold %s: %w", path, err)
	}

	return os.NewFile(uintptr(handle), path), nil
}
