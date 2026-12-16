package platform

import (
	"errors"
	"io"
	"os"
)

// WriteError reports a file that this machine did not let phpv write: a disk
// with no space left, a folder where the user may not write, or a file that
// another program holds. It sets that apart from the failure of what the
// file is written from, like a download or a zip.
type WriteError struct {
	Path string
	Err  error
}

// Error names the file and the cause.
func (e *WriteError) Error() string {
	return "write " + e.Path + ": " + e.Err.Error()
}

// Unwrap returns the cause.
func (e *WriteError) Unwrap() error {
	return e.Err
}

// StoreFile copies src into file, flushes it to the disk and closes it, on
// every path: Windows removes no open file. The flush is for a file that is
// renamed into place next, so it is never one that the disk has not stored
// yet. A failure of file is a *WriteError, and one of src comes as it is.
func StoreFile(file *os.File, src io.Reader) error {
	if err := copyInto(file, src); err != nil {
		return errors.Join(err, file.Close())
	}

	if err := file.Sync(); err != nil {
		return errors.Join(&WriteError{Path: file.Name(), Err: err}, file.Close())
	}

	return closeFile(file)
}

// fillFile does what StoreFile does, without the flush.
func fillFile(file *os.File, src io.Reader) error {
	if err := copyInto(file, src); err != nil {
		return errors.Join(err, file.Close())
	}

	return closeFile(file)
}

// copyInto copies src into file.
func copyInto(file *os.File, src io.Reader) error {
	_, err := io.Copy(fileWriter{file}, src)

	return err
}

// closeFile closes file, and makes a close that fails a *WriteError.
func closeFile(file *os.File) error {
	if err := file.Close(); err != nil {
		return &WriteError{Path: file.Name(), Err: err}
	}

	return nil
}

// fileWriter writes to file, and makes a write that fails a *WriteError.
type fileWriter struct {
	file *os.File
}

// Write writes p to the file.
func (w fileWriter) Write(p []byte) (int, error) {
	n, err := w.file.Write(p)
	if err != nil {
		err = &WriteError{Path: w.file.Name(), Err: err}
	}

	return n, err
}
