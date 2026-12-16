package download

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/joalvm/phpv/internal/platform"
)

// FileFrom downloads one file into dest from the first of urls that gives
// it whole and, when sha256 is not empty, with that SHA-256, and returns
// that URL. Before each URL it calls trying with the URL and the error of
// the URL before it, nil for the first, and stops with the error trying
// returns. Each URL gets the retries of File.
//
// Any error of one URL moves on to the next: a network error, a timeout,
// any status, a sum that does not match, a file larger than
// Options.MaxFileSize, or a redirect to http. Four errors stop at once: the
// end of ctx, ErrInterrupted, and a *platform.WriteError or a *ReplaceError,
// which are about this machine and not about the source. When every URL
// fails, the error is a *SourcesError. dest changes only on success, as with
// File.
func (c *Client) FileFrom(ctx context.Context, urls []string, dest, sha256 string, trying func(url string, failed error) error) (string, error) {
	if len(urls) == 0 {
		return "", fmt.Errorf("download %s: no URL to download it from", filepath.Base(dest))
	}

	failures := make([]SourceFailure, 0, len(urls))

	var last error

	for _, url := range urls {
		if err := trying(url, last); err != nil {
			return "", err
		}

		err := c.File(ctx, url, dest, sha256)
		if err == nil {
			return url, nil
		}

		if stopsSources(ctx, err) {
			return "", err
		}

		failures = append(failures, SourceFailure{URL: url, Err: err})
		last = err
	}

	return "", &SourcesError{Failures: failures}
}

// stopsSources reports whether err of one URL ends FileFrom without the
// next URL: the caller's context ended, the user interrupted the download,
// or this machine refused the file, as it would refuse it from any other URL.
func stopsSources(ctx context.Context, err error) bool {
	if ctx.Err() != nil || errors.Is(err, ErrInterrupted) {
		return true
	}

	_, write := errors.AsType[*platform.WriteError](err)
	_, replace := errors.AsType[*ReplaceError](err)

	return write || replace
}
