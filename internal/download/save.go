package download

import (
	"context"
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
// platform.RenameWithin does. A failure removes the temporary file. A
// temporary file that this machine does not let it write is a
// *platform.WriteError, which is no failure of address.
func save(body io.Reader, address, dest, want string, busyWait time.Duration) (err error) {
	// A run that dies here leaves a .tmp-* file, which the next run
	// removes, as it does every leftover of an interrupted run.
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".tmp-"+filepath.Base(dest)+"-*")
	if err != nil {
		return &platform.WriteError{Path: dest, Err: err}
	}

	defer func() {
		if err == nil {
			return
		}

		if removeErr := os.Remove(tmp.Name()); removeErr != nil {
			err = errors.Join(err, removeErr)
		}
	}()

	var size byteCount

	hash := sha256.New()
	if err := platform.StoreFile(tmp, io.TeeReader(body, io.MultiWriter(hash, &size))); err != nil {
		return fmt.Errorf("download %s: %w", address, err)
	}

	sum := hex.EncodeToString(hash.Sum(nil))
	if want != "" && !strings.EqualFold(sum, want) {
		return &ChecksumError{URL: address, Expected: want, Actual: sum, Size: int64(size)}
	}

	if err := platform.RenameWithin(tmp.Name(), dest, busyWait); err != nil {
		return &ReplaceError{URL: address, Dest: dest, Err: err}
	}

	return nil
}

// byteCount counts the bytes written to it.
type byteCount int64

// Write adds the length of p, and never fails.
func (n *byteCount) Write(p []byte) (int, error) {
	*n += byteCount(len(p))

	return len(p), nil
}

// heldBody reads a body until ctx ends. A body that the server already sent
// whole goes on arriving after that, and would replace the destination of a
// download that the user stopped.
type heldBody struct {
	ctx  context.Context
	body io.Reader
}

// Read reads from the body, and fails once ctx has ended.
func (b *heldBody) Read(p []byte) (int, error) {
	n, err := b.body.Read(p)
	if ended := b.ctx.Err(); ended != nil {
		return n, ended
	}

	return n, err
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
