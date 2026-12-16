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

	temp := filepath.Join(filepath.Dir(path), ".tmp-"+filepath.Base(path)+"-"+rand.Text())

	if err := writeTemp(temp, data); err != nil {
		return &platform.WriteError{Path: path, Err: err}
	}

	if err := h.Rename(temp, path); err != nil {
		return &platform.WriteError{Path: path, Err: errors.Join(err, os.Remove(temp))}
	}

	return nil
}

// writeTemp creates the new file temp with data, synced to disk: renamed
// before its data reaches the disk, a crash could leave path empty. On
// failure it removes what it created.
func writeTemp(temp string, data []byte) error {
	file, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}

	if err := errors.Join(writeAndSync(file, data), file.Close()); err != nil {
		return errors.Join(err, os.Remove(temp))
	}

	return nil
}

func writeAndSync(file *os.File, data []byte) error {
	if _, err := file.Write(data); err != nil {
		return err
	}

	return file.Sync()
}
