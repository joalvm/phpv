package download

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/joalvm/phpv/internal/platform"
)

// save writes body into a temporary file beside dest, checks its sum
// against want when want is not empty, and renames it over dest, trying
// again for up to busyWait a rename that Windows refuses as busy, as
// platform.RenameWithin does. A failure removes the temporary file.
func save(body io.Reader, address, dest, want string, busyWait time.Duration) (err error) {
	// A run that dies here leaves a .tmp-* file, which the next run
	// removes, as it does every leftover of an interrupted run.
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".tmp-"+filepath.Base(dest)+"-*")
	if err != nil {
		return fmt.Errorf("save %s: %w", address, err)
	}

	defer func() {
		if err == nil {
			return
		}

		if removeErr := os.Remove(tmp.Name()); removeErr != nil {
			err = errors.Join(err, removeErr)
		}
	}()

	sum, err := fill(tmp, body)
	if err != nil {
		return fmt.Errorf("download %s: %w", address, err)
	}

	if want != "" && !strings.EqualFold(sum, want) {
		return &ChecksumError{URL: address, Expected: want, Actual: sum}
	}

	if err := platform.RenameWithin(tmp.Name(), dest, busyWait); err != nil {
		return &ReplaceError{URL: address, Dest: dest, Err: err}
	}

	return nil
}

// fill copies body into file, flushes it to the disk and closes it, and
// returns the SHA-256 of what it wrote. The flush comes before the
// rename, so the file that takes dest's place is never one the disk has
// not stored yet. file is closed on every path: Windows removes no open
// file.
func fill(file *os.File, body io.Reader) (sum string, err error) {
	defer closeInto(&err, file)

	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(file, hash), body); err != nil {
		return "", err
	}

	if err := file.Sync(); err != nil {
		return "", err
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}

// cappedBody reads a body of at most bound bytes. The first byte past the
// bound fails the read with a *SizeError, and no byte past it comes out.
type cappedBody struct {
	body  io.Reader
	url   string
	bound int64

	// left is how many bytes may still come out.
	left int64
}

// Read reads the body. It asks for one byte more than may come out, so a
// body that has more than the bound is seen, and one of exactly the bound
// is not an error.
func (b *cappedBody) Read(p []byte) (int, error) {
	if int64(len(p)) > b.left+1 {
		p = p[:b.left+1]
	}

	n, err := b.body.Read(p)
	if int64(n) > b.left {
		n = int(b.left)
		b.left = 0

		return n, &SizeError{URL: b.url, Bound: b.bound}
	}

	b.left -= int64(n)

	return n, err
}
