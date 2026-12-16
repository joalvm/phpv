package download

import (
	"io"
	"time"
)

// defaultProgressEvery is how often a download reports its progress when
// Options.ProgressEvery is zero: ten times a second at most.
const defaultProgressEvery = 100 * time.Millisecond

// Progress says how far one attempt of a file download is.
type Progress struct {
	// URL is the address of the attempt.
	URL string

	// Received is how many bytes of the body the attempt has written so
	// far. Each attempt of a download starts again from zero, since no
	// request asks for part of a file.
	Received int64

	// Total is the Content-Length of the response of this attempt, or -1
	// when the server gives none.
	Total int64

	// Done is true on the last report of an attempt, whether it ended with
	// the whole file or with an error.
	Done bool
}

// follow returns body, wrapped to report its progress to the Progress
// option, and the function that reports the end of the attempt. Without a
// Progress it returns body itself and a function that does nothing.
func (c *Client) follow(body io.Reader, address string, total int64) (io.Reader, func()) {
	if c.progress == nil {
		return body, func() {}
	}

	followed := &followedBody{body: body, report: c.progress, every: c.progressEvery, address: address, total: total, now: time.Now}
	followed.last = followed.now()

	return followed, followed.end
}

// followedBody counts the bytes that an attempt reads from its body and
// reports them. Every attempt gets its own, so a retry or the next address
// counts from zero.
type followedBody struct {
	body    io.Reader
	report  func(Progress)
	every   time.Duration
	address string
	total   int64

	// now reads the clock, which a test replaces.
	now func() time.Time

	received int64

	// last is when the body started, then when it last reported.
	last time.Time
}

// Read reads the body and reports it when a read brought bytes and the
// last report is at least one interval old.
func (f *followedBody) Read(p []byte) (int, error) {
	n, err := f.body.Read(p)
	f.received += int64(n)

	if n == 0 {
		return n, err
	}

	if now := f.now(); now.Sub(f.last) >= f.every {
		f.last = now
		f.report(f.progress(false))
	}

	return n, err
}

// end reports that the attempt is over.
func (f *followedBody) end() {
	f.report(f.progress(true))
}

func (f *followedBody) progress(done bool) Progress {
	return Progress{URL: f.address, Received: f.received, Total: f.total, Done: done}
}
