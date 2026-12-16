// Package download gets texts and files over HTTP. It is the only package
// of phpv that imports net/http, so every download follows one set of
// rules: a timeout for the response headers, another for a body that
// stays silent, retries with a backoff that doubles, the proxy of the
// environment, and a SHA-256 check before a file takes its place.
package download

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/joalvm/phpv/internal/platform"
)

// maxTextSize bounds what Text reads into memory. The largest text phpv
// reads, the archives listing of downloads.php.net, is under 1 MiB.
const maxTextSize = 16 << 20

// The production values that a zero Options stands for.
const (
	defaultHeaderTimeout  = 30 * time.Second
	defaultSilenceTimeout = 30 * time.Second
	defaultRetries        = 3
	defaultBackoff        = time.Second
	defaultMaxFileSize    = 512 << 20
)

// Options tunes a Client. Its zero value holds the production values;
// tests set the waits in milliseconds.
type Options struct {
	// UserAgent goes in the User-Agent header of every request. Empty
	// keeps Go's own.
	UserAgent string

	// HeaderTimeout bounds the wait for the response headers of each
	// attempt, the connection and the proxy included. Zero means 30
	// seconds.
	HeaderTimeout time.Duration

	// SilenceTimeout bounds how long a body may send nothing. A slow body
	// that keeps sending is never cut. Zero means 30 seconds.
	SilenceTimeout time.Duration

	// Retries is how many times a failed request is sent again. Zero
	// means 3, and a negative number means none.
	Retries int

	// Backoff is the wait before the first retry, doubled before each
	// next one. Zero means 1 second.
	Backoff time.Duration

	// MaxFileSize bounds a file that File saves, in bytes. A file whose
	// Content-Length is larger is refused before its body is read, and a
	// body that passes the bound stops as soon as it does, both with a
	// *SizeError. Zero means 512 MiB.
	MaxFileSize int64

	// BusyWait is how long a file that takes the place of another waits
	// for Windows to let go of that one, which a program that runs it
	// holds. Zero means platform.BusyWait, 2 seconds; a test sets
	// milliseconds.
	BusyWait time.Duration

	// Interruptible returns a context that ends when the user interrupts the
	// program, and the function that gives the interruption back to whoever
	// had it. File and FileFrom hold it while a file downloads, so Ctrl-C
	// ends the download with ErrInterrupted, and the program cleans up and
	// says so, instead of ending the program halfway through a line. Nil
	// means that an interruption is not theirs.
	Interruptible func(ctx context.Context) (context.Context, context.CancelFunc)

	// Proxy chooses the proxy of each request. Nil means
	// http.ProxyFromEnvironment, which reads HTTPS_PROXY and NO_PROXY.
	Proxy func(*http.Request) (*url.URL, error)

	// Progress, when not nil, hears how far each attempt of File and
	// FileFrom is, from the goroutine that copies the body. Text never
	// reports.
	Progress func(Progress)

	// ProgressEvery is the least time between two reports of an attempt
	// that are not its last, counted from the start of its body. Zero
	// means 100 milliseconds. A negative duration reports every read that
	// brings bytes, which a test uses: the clock of Windows moves in steps
	// of about half a millisecond, so no positive interval is short enough
	// to report two reads that come close together.
	ProgressEvery time.Duration
}

// Client gets texts and files over HTTP. It is safe for concurrent use.
type Client struct {
	httpClient     *http.Client
	userAgent      string
	headerTimeout  time.Duration
	silenceTimeout time.Duration
	retries        int
	backoff        time.Duration
	maxFileSize    int64
	busyWait       time.Duration
	interruptible  func(ctx context.Context) (context.Context, context.CancelFunc)
	progress       func(Progress)
	progressEvery  time.Duration
}

// New returns a Client that follows opts.
func New(opts Options) *Client {
	proxy := opts.Proxy
	if proxy == nil {
		proxy = http.ProxyFromEnvironment
	}

	interruptible := opts.Interruptible
	if interruptible == nil {
		interruptible = context.WithCancel
	}

	return &Client{
		httpClient:     &http.Client{Transport: &http.Transport{Proxy: proxy}, CheckRedirect: checkRedirect},
		userAgent:      opts.UserAgent,
		headerTimeout:  cmp.Or(opts.HeaderTimeout, defaultHeaderTimeout),
		silenceTimeout: cmp.Or(opts.SilenceTimeout, defaultSilenceTimeout),
		retries:        cmp.Or(opts.Retries, defaultRetries),
		backoff:        cmp.Or(opts.Backoff, defaultBackoff),
		maxFileSize:    cmp.Or(opts.MaxFileSize, defaultMaxFileSize),
		busyWait:       cmp.Or(opts.BusyWait, platform.BusyWait),
		interruptible:  interruptible,
		progress:       opts.Progress,
		progressEvery:  cmp.Or(opts.ProgressEvery, defaultProgressEvery),
	}
}

// maxRedirects is the most redirects one request follows, as many as
// net/http follows by default.
const maxRedirects = 10

// checkRedirect follows a redirect as net/http does by default, and
// refuses one that leaves https for http: the download would then travel
// in clear text, where anyone on the way can change it.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}

	if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return ErrInsecureRedirect
	}

	return nil
}

// Text returns the body of url. A body over 16 MiB is an error.
func (c *Client) Text(ctx context.Context, url string) (string, error) {
	var text string

	err := c.get(ctx, url, func(body io.Reader, _ int64) error {
		read, err := io.ReadAll(io.LimitReader(body, maxTextSize+1))
		if err != nil {
			return fmt.Errorf("download %s: %w", url, err)
		}

		if len(read) > maxTextSize {
			return fmt.Errorf("download %s: the body passes %d bytes", url, maxTextSize)
		}

		text = string(read)

		return nil
	})

	return text, err
}

// File downloads url into dest. The body goes to a temporary file beside
// dest, which takes dest's place in one rename once the whole body is
// there and, when sha256 is not empty, its SHA-256 matches. A failure
// removes the temporary file and leaves dest as it was.
//
// A file larger than Options.MaxFileSize is a *SizeError, from its
// Content-Length before the body is read, or as soon as the body passes
// the bound. It is not retried.
//
// An interruption that Options.Interruptible tells of is ErrInterrupted.
//
// When Options.Progress is set, File reports each attempt that gets a
// response body, and ends each with one report whose Done is true.
func (c *Client) File(ctx context.Context, url, dest, sha256 string) error {
	held, release := c.interruptible(ctx)
	defer release()

	err := c.get(held, url, func(body io.Reader, size int64) error {
		// The count sits above the bound, so it holds only the bytes that
		// the copy gets.
		counted, end := c.follow(&cappedBody{body: body, url: url, bound: c.maxFileSize, left: c.maxFileSize}, url, size)
		defer end()

		if size > c.maxFileSize {
			return &SizeError{URL: url, Bound: c.maxFileSize}
		}

		return save(&heldBody{ctx: held, body: counted}, url, dest, sha256, c.busyWait)
	})
	if err != nil && held.Err() != nil && ctx.Err() == nil {
		return ErrInterrupted
	}

	return err
}
