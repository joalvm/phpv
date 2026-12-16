package home

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/joalvm/phpv/internal/platform"
)

// WriteFile writes data to path in one step, so a reader finds the old
// content or the new one, never half of either. It writes a temporary file
// in the folder of path, syncs it to disk, and renames it over path, as
// Rename does, so a file that a program holds makes it wait the busy wait of
// the Home. On any failure it removes the temporary file, path keeps what it
// held, and the error is a *platform.WriteError of path. A path that is
// read-only is a *ReadOnlyError, before any write: Windows would refuse the
// rename as a busy file. The folder of path must exist.
func (h Home) WriteFile(path string, data []byte) error {
	if IsReadOnly(path) {
		return fmt.Errorf("write %s: %w", path, &ReadOnlyError{Path: path})
	}

	temp, err := WriteTemp(path, data)
	if err != nil {
		return &platform.WriteError{Path: path, Err: err}
	}

	if err := h.Rename(temp, path); err != nil {
		return &platform.WriteError{Path: path, Err: errors.Join(err, os.Remove(temp))}
	}

	return nil
}

// WriteTemp writes data to a new file in the folder of path, synced to disk:
// renamed over path before its data reaches the disk, a crash could leave
// path empty. Its name starts with .tmp-, so Clean removes it when a run
// stops before the rename. It returns the path of the file, and on failure it
// removes what it created.
func WriteTemp(path string, data []byte) (string, error) {
	temp := filepath.Join(filepath.Dir(path), ".tmp-"+filepath.Base(path)+"-"+rand.Text())

	file, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}

	if err := errors.Join(writeAndSync(file, data), file.Close()); err != nil {
		return "", errors.Join(err, os.Remove(temp))
	}

	return temp, nil
}

func writeAndSync(file *os.File, data []byte) error {
	if _, err := file.Write(data); err != nil {
		return err
	}

	return file.Sync()
}
