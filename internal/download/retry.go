package download

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"
)

// get sends a GET of address and hands the body to consume, with its
// Content-Length, -1 when the response has none, again after a failure
// that a retry may fix, waiting a backoff that doubles each time. consume
// names address in its errors.
func (c *Client) get(ctx context.Context, address string, consume func(body io.Reader, size int64) error) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return fmt.Errorf("get %s: %w", address, err)
	}

	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}

	wait := c.backoff

	for attempt := 0; ; attempt++ {
		retry, err := c.attempt(req, address, consume)
		if !retry || attempt >= c.retries {
			return err
		}

		if err := sleep(ctx, wait); err != nil {
			return fmt.Errorf("get %s: %w", address, err)
		}

		wait *= 2
	}
}

// attempt sends req once and hands its body to consume. It reports
// whether a retry may fix its failure: a failure of the network or of
// the server may pass, one of consume or of the caller's context does
// not.
func (c *Client) attempt(req *http.Request, address string, consume func(io.Reader, int64) error) (retry bool, err error) {
	ctx, cancel := context.WithCancelCause(req.Context())
	defer cancel(nil)

	resp, err := c.send(req.WithContext(ctx), address, cancel)
	if err != nil {
		return req.Context().Err() == nil && !errors.Is(err, ErrInsecureRedirect), err
	}

	defer closeInto(&err, resp.Body)

	if resp.StatusCode != http.StatusOK {
		return retryableStatus(resp.StatusCode), &StatusError{URL: address, Code: resp.StatusCode}
	}

	body := watch(resp.Body, c.silenceTimeout, cancel)
	defer body.timer.Stop()

	if err := consume(body, resp.ContentLength); err != nil {
		return req.Context().Err() == nil && body.failed, err
	}

	return false, nil
}

// send sends req and waits for its response headers. When they take
// longer than the header timeout, it cancels the attempt and reports the
// timeout, which caused whatever else went wrong.
func (c *Client) send(req *http.Request, address string, cancel context.CancelCauseFunc) (*http.Response, error) {
	timer := time.AfterFunc(c.headerTimeout, func() { cancel(errNoHeaders) })

	resp, err := c.httpClient.Do(req)
	if timer.Stop() {
		return resp, err
	}

	err = fmt.Errorf("get %s: %w", address, errNoHeaders)
	if resp != nil {
		closeInto(&err, resp.Body)
	}

	return nil, err
}

// retryableStatus reports whether a retry may fix a response with code:
// a server error, or a server that asks the client to slow down.
func retryableStatus(code int) bool {
	return (code >= 500 && code < 600) || code == http.StatusTooManyRequests
}

// sleep waits for d, or until ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// closeInto closes closer and adds its failure, if any, to err.
func closeInto(err *error, closer io.Closer) {
	if closeErr := closer.Close(); closeErr != nil {
		*err = errors.Join(*err, closeErr)
	}
}

// watchedBody reads a response body and cancels its attempt when the body
// stays silent past its timeout. It records whether a read failed, which
// is what makes a failure of consume worth a retry.
type watchedBody struct {
	body    io.Reader
	timeout time.Duration
	timer   *time.Timer
	silent  atomic.Bool
	failed  bool
}

func watch(body io.Reader, timeout time.Duration, cancel context.CancelCauseFunc) *watchedBody {
	watched := &watchedBody{body: body, timeout: timeout}
	watched.timer = time.AfterFunc(timeout, func() {
		watched.silent.Store(true)
		cancel(errSilent)
	})

	return watched
}

// Read reads the body, and every byte that comes starts the silence over.
// A read that the silence timeout cut returns errSilent.
func (w *watchedBody) Read(p []byte) (int, error) {
	n, err := w.body.Read(p)
	if n > 0 {
		w.timer.Reset(w.timeout)
	}

	if err == nil || errors.Is(err, io.EOF) {
		return n, err
	}

	w.failed = true

	if w.silent.Load() {
		return n, errSilent
	}

	return n, err
}
