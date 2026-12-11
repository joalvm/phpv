package platform

import (
	"errors"
	"io"
	"io/fs"
	"os"
)

// CreateFile writes src into a new file at path, with permission perm. A
// file already there is an error that matches fs.ErrExist.
//
// It is for a file that phpv, or a test, runs next, like the php.exe of a
// build. On the systems other than Windows, a program that starts while
// the file is open for writing keeps a copy of that open file until it
// runs its own program, and the system refuses to run a file that anyone
// holds open for writing, with "text file busy". While CreateFile holds
// the file open, no program starts, so none ever holds it: the file is
// closed, and safe to run, when CreateFile returns.
func CreateFile(path string, perm fs.FileMode, src io.Reader) (err error) {
	release := holdForks()
	defer release()

	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, src); err != nil {
		return errors.Join(err, out.Close())
	}

	return out.Close()
}
