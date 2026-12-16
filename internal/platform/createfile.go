package platform

import (
	"io"
	"io/fs"
	"os"
)

// CreateFile writes src into a new file at path, with permission perm. A
// file already there is an error that matches fs.ErrExist. A failure of the
// file is a *WriteError, and one of src comes as it is.
//
// It is for a file that phpv, or a test, runs next, like the php.exe of a
// build. On the systems other than Windows, a program that starts while
// the file is open for writing keeps a copy of that open file until it
// runs its own program, and the system refuses to run a file that anyone
// holds open for writing, with "text file busy". While CreateFile holds
// the file open, no program starts, so none ever holds it: the file is
// closed, and safe to run, when CreateFile returns.
func CreateFile(path string, perm fs.FileMode, src io.Reader) error {
	return createFile(path, perm, src, fillFile)
}

// CreateStoredFile does what CreateFile does, and flushes the file to the
// disk as StoreFile does, for a program that replaces another one: after a
// power cut that comes next, the disk holds one of the two, whole. A build
// of PHP has a hundred files and installs again, so it goes without.
func CreateStoredFile(path string, perm fs.FileMode, src io.Reader) error {
	return createFile(path, perm, src, StoreFile)
}

// createFile creates the file at path and hands it to write, which fills
// and closes it, while no program starts.
func createFile(path string, perm fs.FileMode, src io.Reader, write func(*os.File, io.Reader) error) error {
	release := holdForks()
	defer release()

	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return &WriteError{Path: path, Err: err}
	}

	return write(out, src)
}
